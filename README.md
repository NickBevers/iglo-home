# iglo-home

The TV app of [Iglo-OS](https://github.com/NickBevers/iglo-os): one home
screen on a Raspberry Pi 4 for films and series (Jellyfin), music
([iglo-music](https://github.com/NickBevers/iglo-music)) and games
(Moonlight). It replaces Kodi. See [docs/plan.md](docs/plan.md).

## Development preview

Run `./scripts/dev-browser` to build your current checkout and serve the TV
interface at `http://127.0.0.1:8080`. Use Go and Git credentials with read
access to the private iglo-music API. Press Ctrl-C to stop the preview.
For a demo with sample data, run `./scripts/demo-tv`.

The dev launcher reads `~/.config/iglo-home/dev.json`, respecting
`XDG_CONFIG_HOME`. Edit that local file with your live service settings as
described below. Set a separate `state_dir` for the preview and give it a
distinct `iglo_video.device_label` so it pairs as its own device. Use
`IGLO_DEV_CONFIG` or `IGLO_DEV_LISTEN` to override the config or loopback
address. On first launch, open Films and series and approve the browser
device in Iglo-OS Manager.

For the Pi Music player use its HTTPS address as `music.url`, its verified
public certificate as `music.ca_file`, and the mode 0600 local player token
file as `music.token_file`. The app uses that certificate only for this
Music connection and checks that it matches the URL's host. This setup
shares the Pi's live queue and sends Music playback to the Pi.

For a local clip, use `go run ./cmd/iglo-home -display web -play /path/to/clip.mkv`
with mpv installed. Press F10 in the browser to open it. Space pauses
or resumes, and Backspace stops and returns to the menu. On the TV, start
with `-display drm` and use the Menu action.

During film playback, Left seeks backward and Right seeks forward. One tap
moves ten seconds. Tap the same arrow quickly twice for 30 seconds, three
times for a minute, or four times for two minutes. Each additional tap
adds another minute.
The timeline previews the destination and seeks once after the last tap.
Press Up to show or hide the timeline. Down or Back dismisses it. Back exits
the video when the timeline is closed. Previous and Next skip one minute on
remotes that have those keys.

An optional `-config FILE` reads JSON. The `drm` section accepts `device`
and `connector`. The `input` section accepts `cec_device`, `evdev_paths`,
`disable_cec`, and `disable_evdev`. The `mpv` section accepts `binary`,
`hwdec`, `drm_mode`, `drm_format`, `audio_device`, and `audio_spdif`. Omit
values to use the defaults. For a Pi 4 used for SDR playback, set
`mpv.sdr_video_overlay` to `true` to send hardware decoded SDR video directly
to the display plane.

For HDMI audio that drops out after seeking, set `mpv.audio_stream_silence`
to `true` to keep the audio output active during seeks and pauses. Check
audio sync on your TV after enabling it. This option defaults to off.

For LG televisions with Network IP Control, add a `tv_brightness` section
with `ip` set to the TV's private IP address and `key_file` set to a mode
0600 file containing its generated IP Control keycode. The Pi needs access
to TCP port 9761 on the TV. Use Settings › General › TV brightness to set
OLED Pixel Brightness with Left and Right. A quick series of presses sends
one adjustment. The slider starts at 50 the first time and remembers
the last level it applied. Picture presets and manual changes on the TV
can have different levels.

To use a local video on the Music Now Playing screen, set
`music.backdrop_video` to an MP4 file the Iglo Home service can read.
Select Video in Now Playing to start the silent loop. The first playback
button press reveals the controls without changing the music. Select the
screen icon or press Back to return to Now Playing. The video stays
undimmed while music plays. Pausing music also pauses the video and
allows OLED idle care to dim it.

On a Pi 4 with an HDR10 TV, compatible HEVC HDR10 and HDR10+ video uses the
same direct scanout path at the source resolution. HDR10+ uses its HDR10
base layer. Iglo Video and local files also use direct HLG output for
compatible 10 bit HEVC on a display that advertises HLG. The dashboard
returns to its SDR mode when you exit playback. The
`mpv.disable_hdr10_scanout` option disables both direct HDR paths.
Jellyfin and Iglo Video provide stream metadata. Local files use
`ffprobe` when it is installed.

For HDR, Iglo Home uses an available HDMI refresh rate that matches the
video cadence at the current output resolution. Use `mpv.drm_mode` to select
a fixed mode. Other HDR formats and failed scanout attempts use the GPU
renderer. Set `mpv.hdr_render_size` to `"1280x720"` if that renderer drops
frames. Set `mpv.disable_hdr10_scanout` to `true` to use the GPU renderer
for all HDR formats.

The home screen has buttons for Films and series, Music, Games and Settings
over the igloo scene, with the titles you can continue below. Settings has
build, display, input and service details. Under **Appearance**, press **OK**
to turn the animated background on or off. It moves the igloo scene and pans
a forest photograph on Now Playing while Music plays.
Motion is off by default. Iglo Home saves the choice in its
state directory.

| Remote | Web view keyboard | What it does |
| --- | --- | --- |
| Left, Right | Left and right arrows | Move within a row on the home screen, or a list |
| Up, Down | Up and down arrows | Move between the home buttons and the titles, or through a list |
| OK | Enter | Open the selected app or row |
| Back | Backspace, Escape | Return to the previous screen |
| Home | Home | Go back to the start. During a game, go to the page of that game |

During a game, Back on the TV remote does the same as Home, because some TVs
keep Home for themselves. Back on a controller or a keyboard belongs to the
game. A short press of Home on a controller does nothing during a game. Hold
it for one second instead.

Jellyfin rows display posters or episode stills when available. Music rows
show cover art when the music library provides it.

The menus draw at 1920 by 1080 and the DRM backend scales them to the
TV output mode. See [the Raspberry Pi installer](deploy/README.md) for
install and update instructions.

## Phase 0

Boot the Pi from a spare SD card with Raspberry Pi OS Lite 64 bit. Run the
test from the Pi's HDMI console with the TV in view.

```sh
cp scripts/phase0/phase0.conf.example scripts/phase0/phase0.conf
```

Fill in the media paths or Jellyfin item IDs in `scripts/phase0/phase0.conf`.
Run the test as root from a writable directory. It installs the test tools
from APT, plays your samples, and asks about what you see and hear on the TV.

```sh
sudo ./scripts/phase0/run.sh
```

The runner prints the report path at the end. Use `sudo cat` on that file to
copy the Markdown report. It records the measured values, tool versions,
and results for each check.

## Films and series

Enable Quick Connect in Jellyfin and open Films and series on the TV.
In a signed in Jellyfin app, open Quick Connect and enter the code shown
on the TV. Select **Check approval** on the TV. Iglo Home saves the session
with mode 0600 under `state_dir`. Configure Jellyfin with its base URL.
This example uses an IP address.

```json
{
  "jellyfin": {
    "url": "http://192.168.1.20:8096",
    "libraries": {"Anime": {"audio": "jpn,ja", "subtitles": "eng,en"}}
  }
}
```

Set `jellyfin.discover` to `true` to use the standard Iglo-OS
`jellyfin.iglo.local` mDNS name. An explicit `jellyfin.url` takes
precedence. Install the Iglo-OS CA on the Pi before using its HTTPS address.

Films and series prefers Japanese audio and English subtitles in Anime
libraries. For other libraries it prefers English audio and English
subtitles. Dutch libraries and titles with Dutch original or default audio
use Dutch audio and Dutch subtitles when available. Iglo Video uses the
file's default or first audio track to infer the original language.
If a preferred audio track is missing, the player uses the source default.
If a preferred subtitle is missing, subtitles start off.

On the TV, open **Settings → Playback defaults** to edit Anime, Movies,
Series, or Dutch titles. Select a category with OK and use Left or Right
to change a preference. Press OK to save both choices and return to the
category list, or Back to discard your edits. Saved choices apply the next
time a video opens. Choose the default again to use the provider or library
configuration.

Library keys match names or IDs. An explicit library entry overrides its
built in rule. Omit a language in that entry to use the player default.
Use `"off"` to turn subtitles off. For a Jellyfin address ending in
`.local`, make sure the system resolves it for mpv, for example with
`libnss-mdns` on Raspberry Pi OS. For HTTPS, the device must trust the
certificate.

### Iglo Video

Iglo-OS can serve films and series with its own Iglo Video service
instead of Jellyfin. Set `video_provider` to `"iglo-video"` to use it.
Leave it out, or set `"jellyfin"`, to keep Jellyfin. The screens stay the
same either way.

```json
{
  "video_provider": "iglo-video",
  "iglo_video": {
    "address": "192.168.1.30:8791",
    "server_name": "video.iglo.local",
    "root_ca_file": "/var/lib/iglo-home/iglo-root.pem",
    "root_sha256": "the 64 hex digits of the root fingerprint",
    "device_label": "Living Room TV",
    "libraries": {"Anime": {"audio": "jpn,ja", "subtitles": "eng,en"}}
  }
}
```

| Key | What it is |
| --- | --- |
| `address` | The IP address and HTTPS port of the Iglo Video container. |
| `server_name` | The name on its certificate. The default is `video.iglo.local`. |
| `root_ca_file` | The Iglo root CA from the Iglo-OS manager, in PEM. |
| `root_sha256` | The SHA-256 fingerprint of that root, in hex. Colons are fine. |
| `device_label` | The name the manager shows when you approve the TV. |
| `audio_language`, `subtitle_language`, `libraries` | Track choices, as for Jellyfin. Library keys match Iglo Video library labels or IDs. |

Deploy the root and its fingerprint from your laptop. Get the fingerprint
with `openssl x509 -in iglo-root.pem -noout -fingerprint -sha256`. Iglo
Home refuses to start when the file and the fingerprint differ. It dials
the configured IP and sends `server_name` as the TLS name and HTTP host,
so no DNS change is needed. It trusts only that root.

Open Films and series on the TV. It shows a six digit code. Approve it
in Iglo-OS under Apps, Video. The TV checks by itself and opens the
library once you approve. Iglo Home saves the device credential with mode 0600 as
`iglo-video-session.json` under `state_dir`. When the manager revokes the
TV, the screen goes back to pairing.

mpv plays the stream from the configured IP. It gets the device header,
`--tls-ca-file` and `--tls-verify=yes`. The root file mpv reads is a copy
of the verified root, `iglo-video-root.pem` under `state_dir` with mode
0600. mpv checks the IP address on the certificate, which Iglo-OS
includes. It also gets `--stream-lavf-o=max_redirects=0`. The updated
FFmpeg 7.1.5 Raspberry Pi OS build on the test Pi supports this option.
On older builds without it, credential handling depends on the Iglo
Video service serving streams directly. The Jellyfin provider keeps its
own TLS settings.

When the service closes a play session or replaces its file, the TV gets
fresh playback info and reopens the stream where it was.

To let Jellyfin play titles that Iglo Video can't stream or the Pi can't
play directly, keep `video_provider` set to `"iglo-video"` and add a
`jellyfin` block with a `url` or `discover: true`. The TV uses its saved
Jellyfin sign in. To save one, select Jellyfin as the video provider,
sign in with Quick Connect, then select Iglo Video again. Omit the
Jellyfin address and discovery setting to leave fallback off.

The TV looks for a unique Jellyfin match by provider ID first. If there
is no ID match, it looks for the same title and year. For episodes, the
series name and episode numbers must also match.
The detail screen shows **Plays through Jellyfin** for a match.

To try the client against the Iglo-OS fixture server, start
`go run ./dev/videofixture -dir DIR` in Iglo-OS, then run
`scripts/iglo-video-fixture.sh DIR` here. It pairs, approves the code with
curl through the control API, browses, reads a byte range and reports
progress.

## Music

Set `music.url` to the address of the running iglo-music-player. If the
player requires a token, set `music.token_file` to the path to a file
readable only by the Iglo Home account, with mode 0600. The file contains
one token on one line. The Music screen controls that service, so changing
screens or closing the TV shell leaves playback running.

## Games

Install Moonlight Qt and set `games.host` to the Wolf address shown under
Gaming in Iglo-OS. To use a Moonlight executable outside your PATH, set
`games.moonlight` to its path. Open Games on the TV. If Wolf does not know
the TV yet, the page lists the steps to pair it. Select **Show the PIN**
and type the PIN in Iglo-OS Gaming within three minutes. The apps then
show by themselves. Choose an app to start a 1080p60 HEVC
stream. Use Moonlight’s quit shortcut or press Back or Home on the TV remote
to return to the list of apps. On a controller, hold Home for one second.
From a game, the same keys lead to the page of that game. If the connection
is lost during a game, that page says so. The TV then asks the games service
to close the game. Without a network that fails, and the game stays open on
the host.

To show just the console picker and search, pair the game server during
setup and set `games.direct_host` to its address. Configure `games.url`,
`games.ca_file` and the private `games.token_file` for the HTTPS catalog.
Leave `games.host` out to hide Wolf apps.

Without a usable token file, Iglo Home still starts. Games then says that
this TV has no access and what to do. The file must have mode 0600.
Restart Iglo Home after you change it.

To keep Wolf apps as well, use explicit ports for both
servers when they share an IP address. For example, set `games.host` to
`192.168.1.10:47989` and `games.direct_host` to `192.168.1.10:48989`.
Wolf apps always use `games.host`. Catalog games also use that address
when `games.direct_host` is omitted. If the host of the games does not know
the TV, a start says so and offers **Pair this TV**, which pairs with
`games.direct_host`. That host needs its own pairing setup to be open.

## Phone remote

To turn on the phone remote, configure a listener on your home network.

```json
{
  "phone": {
    "listen": "0.0.0.0:8090",
    "access_key_file": "/var/lib/iglo-home/phone-key"
  }
}
```

Open the Pi's LAN address on port 8090 from your phone. The access key
file is optional. When configured, it contains one dedicated key on one
line and has mode 0600. Use the remote to navigate the TV and enter search
text. When Music is configured, **Open Iglo Music** opens the player’s own
phone page for playback and volume controls.
