"""Measure mpv playback without putting Jellyfin credentials in logs or argv."""

import argparse
import json
from pathlib import Path
import re
import signal
import socket
import subprocess
import sys
import time
from urllib.error import HTTPError, URLError
from urllib.parse import parse_qsl, urlencode, urlsplit, urlunsplit
from urllib.request import HTTPRedirectHandler, Request, build_opener
from uuid import UUID


class CheckError(Exception):
    """A message safe to put in the report."""


class NoRedirect(HTTPRedirectHandler):
    def redirect_request(self, *args, **kwargs):
        return None


# Jellyfin 12.4 playback controllers and StreamInfo.ToUrl checked 2026-12-10.
# Iglo-OS installs Jellyfin from its APT repository.
def authorization(token):
    return f'MediaBrowser Token="{token}"'


class Jellyfin:
    def __init__(self, base, token=""):
        self.base = base.rstrip("/")
        url = urlsplit(self.base)
        if (
            url.scheme not in ("http", "https")
            or not url.hostname
            or url.username is not None
            or url.query
            or url.fragment
            or any(char.isspace() for char in base)
        ):
            raise CheckError("JELLYFIN_URL must be an HTTP base URL without credentials or a query.")
        self.token = token

    def request(self, path, body=None):
        request = Request(self.base + path)
        if self.token:
            request.add_header("Authorization", authorization(self.token))
        if body is not None:
            request.data = json.dumps(body).encode()
            request.add_header("Content-Type", "application/json")
        try:
            with build_opener(NoRedirect()).open(request, timeout=10) as response:
                return json.load(response)
        except HTTPError as exc:
            raise CheckError(f"Jellyfin returned HTTP {exc.code}.") from None
        except (URLError, OSError, ValueError):
            raise CheckError("Could not read the Jellyfin response.") from None

    def version(self):
        version = self.request("/System/Info/Public").get("Version", "")
        if not re.fullmatch(r"[0-9][0-9A-Za-z.+-]{0,40}", str(version)):
            raise CheckError("Jellyfin returned no version.")
        return version

    def direct(self, item):
        return f"{self.base}/Videos/{item}/stream?Static=true"

    def transcode(self, item, user_id):
        profile = {
            "Name": "Iglo Home phase 0",
            "MaxStreamingBitrate": 20_000_000,
            "DirectPlayProfiles": [],
            "TranscodingProfiles": [
                {
                    "Type": "Video",
                    "Context": "Streaming",
                    "Protocol": "hls",
                    "Container": "ts",
                    "VideoCodec": "h264",
                    "AudioCodec": "aac",
                    "MaxAudioChannels": "2",
                }
            ],
        }
        body = {
            "UserId": user_id,
            "DeviceProfile": profile,
            "EnableDirectPlay": False,
            "EnableDirectStream": False,
            "EnableTranscoding": True,
            "AllowVideoStreamCopy": False,
        }
        response = self.request(f"/Items/{item}/PlaybackInfo", body)
        sources = response.get("MediaSources") or []
        if not sources:
            raise CheckError("Jellyfin did not identify a source for the test item.")
        source = sources[0]
        video = next((stream for stream in source.get("MediaStreams", []) if stream.get("Type") == "Video"), {})
        codec = str(video.get("Codec") or "").lower()
        profile_name = str(video.get("Profile") or "").lower()
        if codec != "h264" or not (video.get("BitDepth") == 10 or "high 10" in profile_name):
            raise CheckError("Jellyfin did not identify the source as H.264 High 10.")

        url = urlsplit(source.get("TranscodingUrl") or "")
        query = parse_qsl(url.query)
        if (
            url.scheme
            or url.netloc
            or url.path.lower() not in (
                f"/videos/{item}/master.m3u8",
                f"/videos/{UUID(item)}/master.m3u8",
            )
            or ("allowvideostreamcopy", "false") not in [(k.lower(), v.lower()) for k, v in query]
        ):
            raise CheckError("Jellyfin did not return a URL that requires video transcoding.")
        # mpv sends the token in a request header. Leave it out of the URL.
        safe_query = [(key, value) for key, value in query if key.lower() not in ("apikey", "api_key")]
        return self.base + urlunsplit(("", "", url.path, urlencode(safe_query), ""))


# mpv 0.40.0 IPC, input properties and DRM options checked 2026-12-10.
# Trixie package 0.40.0-3+deb13u1. DRM exposes the active mode dimensions and Hz.
class Mpv:
    def __init__(self, link):
        self.link = link
        self.reader = link.makefile("rb")
        self.request_id = 0
        self.loaded = False
        self.ended = False

    def read(self):
        line = self.reader.readline()
        if not line:
            raise CheckError("mpv closed its control connection before playback could be measured.")
        message = json.loads(line)
        if message.get("event") == "file-loaded":
            self.loaded = True
        if message.get("event") == "end-file":
            self.ended = True
        return message

    def command(self, *arguments):
        self.request_id += 1
        message = {"command": arguments, "request_id": self.request_id}
        self.link.sendall(json.dumps(message).encode() + b"\n")
        while True:
            response = self.read()
            if response.get("request_id") == self.request_id:
                return response

    def get(self, name):
        return self.command("get_property", name).get("data")

    def require(self, *arguments):
        if self.command(*arguments).get("error") != "success":
            raise CheckError(f"mpv rejected the {arguments[0]} command.")

    def load(self, source, token):
        if token:
            self.require("loadfile", source, "replace", -1, f"http-header-fields=Authorization: {authorization(token)}")
        else:
            self.require("loadfile", source)
        deadline = time.monotonic() + 25
        while not self.loaded and not self.ended and time.monotonic() < deadline:
            self.read()
        if not self.loaded or self.ended:
            raise CheckError("mpv could not load the test clip on the requested output mode.")


def select_track(player, track_type, codecs, property_name):
    tracks = player.get("track-list") or []
    track = next((item for item in tracks if item.get("type") == track_type and item.get("codec") in codecs), None)
    if track is None:
        raise CheckError(f"Clip has no {' or '.join(codecs)} {track_type} track.")
    player.require("set_property", property_name, track["id"])


def word(value):
    """Only allow known shapes such as codec and pixel-format names in the report."""
    return value if isinstance(value, str) and re.fullmatch(r"[a-z0-9_.-]{1,40}", value) else "unknown"


def number(value):
    return value if type(value) in (float, int) else 0


def near(value, expected, tolerance=0.015):
    return abs(number(value) - expected) < tolerance


def measure(player, args):
    kind = args.kind
    if kind in ("AC3", "EAC3", "TRUEHD"):
        select_track(player, "audio", (kind.lower(),), "aid")
    if kind == "ASS":
        select_track(player, "sub", ("ass", "ssa"), "sid")

    player.require("set_property", "pause", False)
    start = time.monotonic()
    position = 0
    hwdec_start = None
    while not player.ended and time.monotonic() - start < args.seconds + 20:
        position = max(position, number(player.get("time-pos")))
        if position >= 1 and hwdec_start is None:
            hwdec_start = word(player.get("hwdec-current"))
        if position >= args.seconds - 0.5:
            break
        time.sleep(0.25)

    video = player.get("video-params") or {}
    width, height = (number(video.get(key)) for key in ("w", "h"))
    display_width, display_height, display_fps = (
        number(player.get(key)) for key in ("display-width", "display-height", "display-fps")
    )
    tracks = player.get("track-list") or []
    codec = word(next((track.get("codec") for track in tracks if track.get("type") == "video" and track.get("selected")), None))
    fps = number(player.get("container-fps"))
    hwdec = word(player.get("hwdec-current"))
    dropped = number(player.get("frame-drop-count"))
    info = (
        f"Video {width}x{height} {codec} at {fps:.3f} fps. "
        f"DRM mode {display_width}x{display_height} at {display_fps:.3f} Hz. "
        f"hwdec-current {hwdec}. Played {position:.1f} s. Dropped frames {dropped}."
    )
    problems = []
    if position < args.seconds - 0.5:
        problems.append("Playback ended or stalled before the measurement window")
    if not width or not height or not display_width or not display_height or not display_fps:
        problems.append("Video or DRM output unavailable")
    if args.mode:
        target_width, target_height, target_hz = mode_parts(args.mode)
        info += f" Requested {args.mode}."
        if (display_width, display_height) != (target_width, target_height) or not near(display_fps, target_hz):
            problems.append("The active DRM mode did not match the requested mode")
        if width != target_width:
            problems.append("The clip did not have the requested video width")
        if kind != "HDR10" and not near(fps, target_hz):
            problems.append("The clip frame rate did not match the mode")

    if kind == "UHD60" and dropped > max(2, fps * position * 0.01):
        problems.append("More than one percent of 4K60 frames were dropped")

    if kind == "HDR10":
        gamma, primary = word(video.get("gamma")), word(video.get("primaries"))
        info += f" Transfer {gamma}. Primaries {primary}."
        if (codec, gamma, primary) != ("hevc", "pq", "bt.2020"):
            problems.append("The clip did not identify as HDR10 HEVC")
        if hwdec in ("no", "unknown") or hwdec != hwdec_start:
            problems.append("mpv did not confirm stable hardware video decoding")
    if kind in ("AC3", "EAC3", "TRUEHD"):
        audio = word(player.get("audio-out-params/format"))
        info += f" Audio output {audio}."
        if audio != f"spdif-{kind.lower()}":
            problems.append("mpv did not send the requested compressed audio format")
    if kind == "ASS":
        info += " ASS-family subtitle track selected."
    if kind == "HI10P":
        pixel = word(video.get("hw-pixelformat") or video.get("pixelformat"))
        info += f" Server source H.264 High 10. PlaybackInfo required video transcoding. Decoded format {pixel}."
        if codec != "h264" or pixel not in ("nv12", "yuv420p"):
            problems.append("mpv did not receive the expected H.264 transcode")
    if problems:
        raise CheckError(f"{info} {'. '.join(problems)}.")
    return info


def mode_parts(mode):
    match = re.fullmatch(r"(1920|3840)x(1080|2160)@(\d{2}(?:\.\d{1,3})?)", mode)
    if not match:
        raise CheckError("Invalid DRM mode. Use a refresh rate such as 24, 23.976, 60 or 59.94.")
    return int(match[1]), int(match[2]), float(match[3])


def item_id(value, label):
    try:
        return UUID(value).hex
    except ValueError:
        raise CheckError(f"Set {label} to a Jellyfin ID.") from None


def play(args):
    token = ""
    if args.jellyfin:
        token = sys.stdin.readline().strip()
        if not re.fullmatch(r"[A-Za-z0-9_-]{1,128}", token):
            raise CheckError("The Jellyfin key is missing or invalid.")
        server = Jellyfin(args.jellyfin, token)
        item = item_id(args.source, f"{args.kind}_ITEM")
        if args.kind == "HI10P":
            source = server.transcode(item, item_id(args.user_id, "JELLYFIN_USER_ID"))
        else:
            source = server.direct(item)
    else:
        if not Path(args.source).is_file():
            raise CheckError("The configured media file could not be found.")
        source = args.source

    options = [
        "--no-config", "--no-terminal", "--idle=yes", "--pause=yes",
        "--load-scripts=no", "--ytdl=no", "--sub-auto=no",
        "--vo=gpu-next", "--gpu-context=drm", "--fullscreen",
        f"--hwdec={args.hwdec}", "--hwdec-codecs=all",
    ]
    if args.sdr_video_overlay and args.kind == "UHD60":
        options.remove("--vo=gpu-next")
        options += [
            "--vo=gpu", "--gpu-api=opengl", "--profile=fast",
            "--gpu-hwdec-interop=drmprime-overlay", "--drm-draw-plane=overlay",
            "--drm-drmprime-video-plane=primary", "--drm-draw-surface-size=1920x1080",
        ]
    if args.mode:
        mode_parts(args.mode)
        options.append(f"--drm-mode={args.mode}")
    if args.drm_device:
        options.append(f"--drm-device={args.drm_device}")
    if args.connector:
        options.append(f"--drm-connector={args.connector}")
    if args.audio_device:
        options.append(f"--audio-device={args.audio_device}")
    if args.kind in ("AC3", "EAC3", "TRUEHD"):
        options += ["--ao=alsa", f"--audio-spdif={args.kind.lower()}"]
    if args.kind == "ASS":
        options.append("--sub-ass-override=no")
    if args.kind == "HDR10":
        options += ["--target-colorspace-hint=yes", "--drm-format=xrgb2101010"]

    local, remote = socket.socketpair()
    with local, remote:
        local.settimeout(3)
        fd = remote.fileno()
        with subprocess.Popen(
            ["mpv", *options, f"--input-ipc-client=fd://{fd}"],
            pass_fds=(fd,),
            stdin=subprocess.DEVNULL,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
        ) as process:
            remote.close()
            player = Mpv(local)
            try:
                local.settimeout(25)
                player.load(source, token)
                local.settimeout(3)
                return measure(player, args)
            finally:
                player.reader.close()
                local.close()
                try:
                    process.wait(timeout=3)
                except subprocess.TimeoutExpired:
                    process.terminate()
                    try:
                        process.wait(timeout=3)
                    except subprocess.TimeoutExpired:
                        process.kill()


def interrupted(_signum, _frame):
    raise KeyboardInterrupt


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    version = commands.add_parser("version")
    version.add_argument("url")
    playback = commands.add_parser("play")
    playback.add_argument("kind")
    playback.add_argument("source")
    playback.add_argument("--jellyfin", default="")
    playback.add_argument("--user-id", default="")
    playback.add_argument("--seconds", type=int, required=True)
    playback.add_argument("--mode", default="")
    playback.add_argument("--drm-device", default="")
    playback.add_argument("--connector", default="")
    playback.add_argument("--hwdec", default="drm")
    playback.add_argument("--sdr-video-overlay", action="store_true")
    playback.add_argument("--audio-device", default="")
    args = parser.parse_args()
    signal.signal(signal.SIGTERM, interrupted)
    try:
        result = Jellyfin(args.url).version() if args.command == "version" else play(args)
        print(result)
        return 0
    except CheckError as error:
        print(error)
    except TimeoutError:
        print("Timed out waiting for mpv.")
    except (OSError, ValueError, TypeError, AttributeError, KeyError):
        print("Could not complete the measurement. Check the Pi console and media settings.")
    except KeyboardInterrupt:
        return 130
    return 1


if __name__ == "__main__":
    sys.exit(main())
