# Brief: phase 0 and phase 1 of iglo-home

You start iglo-home, the TV app that replaces Kodi on the Raspberry Pi 4.
Read these first, in this order:

1. [AGENTS.md](AGENTS.md): the layout and the rules. They are not optional.
2. [docs/plan.md](docs/plan.md): what iglo-home is, the phases and the risks.
3. In the iglo-music repository: `docs/player-api.md` and `api/player.go`,
   the player that the Music screen will use later.

Nothing is built yet beyond a stub command and CI. This brief covers phase 0
(does the Pi play well on Raspberry Pi OS with mpv) and phase 1 (the shell).
Phase 2 and later get their own brief once phase 0 has passed on the Pi.

## Phase 0: the platform test (`scripts/phase0`)

Nick runs this on the Pi, on a spare SD card with Raspberry Pi OS Lite 64-bit.
You write it; you can't run it. Make it easy to run and its report easy to
read.

- One entry point, `scripts/phase0/run.sh`, run as root on the Pi. Bash,
  `set -euo pipefail`, checked with ShellCheck.
- It installs what it needs from the Raspberry Pi OS repositories (mpv,
  alsa-utils, v4l-utils, cec-utils, edid-decode, moonlight-qt if packaged)
  and prints their versions.
- It checks by itself where it can, and asks Nick a yes or no question where
  only eyes and ears on the TV can tell:
  1. HEVC 4K HDR10 decoded in hardware (mpv's `hwdec-current`), and the TV
     shows its HDR badge (ask).
  2. 24p at a 24 Hz mode, at 1080p and 2160p: the mode mpv sets, and no
     judder (ask).
  3. 4K60 with the LG's Deep Colour on.
  4. Audio passthrough to the LG: Dolby Digital, DD+ and TrueHD (no DTS on
     this TV): the format the TV shows (ask).
  5. ASS subtitles of an anime file, styled (ask).
  6. 10-bit H.264 played through a Jellyfin transcode.
  7. CEC: the remote's arrows, OK and back reach the Pi (`cec-ctl` or
     `cec-client`), and the Pi's CEC address.
  8. Moonlight to Wolf on Iglo-OS in HEVC at 1080p60, if Moonlight installs.
- Test media: Nick gives a folder or a Jellyfin address and a list of files
  in a small config file next to the script (`phase0.conf`, with an
  example committed). Never download media.
- The report is one Markdown file with each check, pass or fail, the
  measured values and the versions, for Nick to paste back.
- `~/Documents/personal/home-setup/pi/` holds the runner that tested the Pi
  under LibreELEC. Read it for which checks mattered and how they were
  measured. Don't copy personal details from it into this repository.

## Phase 1: the shell

The goal is a home screen on the TV that the remote drives, that starts mpv
on a file and comes back. Build it so that almost all of it runs and is
tested on a laptop.

### The display (`internal/display`)

- An interface for a frame buffer of a fixed size (1920 by 1080), with a way
  to show it and to release and take back the screen (for mpv).
- `image`: frames in memory, for tests. Golden image tests compare a drawn
  screen with a PNG in `testdata`, with a small tolerance.
- `web`: for development on a laptop. `iglo-home -display web` serves a page
  on localhost that shows the frames as they change (only the changed
  regions, as PNG over Server-Sent Events or a WebSocket) and sends the
  keyboard back as input. This is how every screen gets built and checked
  without the Pi.
- `drm`: the TV. Pure Go through `golang.org/x/sys/unix` ioctls on
  `/dev/dri/card*`: find the HDMI connector, pick its mode, a dumb buffer
  (two, flipped) at 1920 by 1080, and a plane that scales it to the mode when
  the mode is 4K. Drop DRM master before mpv starts and take it back after.
  Check the ioctls and structs against the kernel headers of the kernel that
  Raspberry Pi OS Lite ships. It can only be tried on the Pi: write a small
  `cmd/drmtest` that shows a test pattern, for Nick to run.

### Drawing and the theme (`internal/ui`, `internal/theme`)

- Text with `golang.org/x/image/font/opentype` and an embedded open font
  (Inter or Atkinson Hyperlegible, OFL; commit the license next to it).
  Cache glyphs.
- Images: posters and covers, decoded once, scaled once, kept in a small
  cache with a size limit.
- Widgets for phase 1: a top bar with the time, a row of tiles (Films and
  series, Music, Games, Settings), a focus ring that moves with the arrows,
  a list, and a dialog.
- Draw only regions that changed. Measure a full redraw and a focus move on a
  laptop and say what you expect on the Pi; Nick measures on the Pi.
- Every colour and size comes from `internal/theme`. TV rules: text at least
  28 px at 1080p, safe margins of 5 percent, a focus that shows from the
  sofa, contrast of at least 4.5 to 1.

### Input (`internal/input`)

- One `Action` type: up, down, left, right, ok, back, home, menu, play/pause,
  stop, next, previous, and text for search.
- Development: the web display's keyboard (arrows, Enter, Backspace for back,
  Space for play/pause, letters for text).
- evdev: `/dev/input/event*` through `x/sys/unix`, for keyboards and the
  8BitDo controller, with a key map in the theme's style (one table).
- CEC: `/dev/cec0` through the kernel CEC API (`CEC_ADAP_S_LOG_ADDRS`,
  `CEC_RECEIVE`, user control pressed and released), mapped to actions. Check
  the API against the kernel headers. Testable only on the Pi: write a
  `cmd/cectest` that prints what the remote sends.

### mpv (`internal/mpv`)

- Start mpv full screen on a file or URL with `--input-ipc-server`, on the
  DRM output, with hardware decoding and the options phase 0 found right.
  Release the display first and take it back when mpv exits.
- Speak the JSON IPC: commands with request IDs, property observation
  (`time-pos`, `pause`, `duration`, `track-list`), events (`end-file`,
  `file-loaded`). Check names against the mpv version Raspberry Pi OS ships.
- Map input actions to mpv while it plays: play/pause, seek, back to stop.
- Test against a fake mpv: a test server on a Unix socket that speaks the
  protocol.

### The app (`internal/app`, `cmd/iglo-home`)

- The home screen with its tiles. Films and series, Music and Games open a
  "coming in phase 2" screen for now; Settings shows the version and the
  display mode.
- A hidden development entry that plays a file or URL with mpv, to prove the
  hand-over of the screen.
- Flags: `-display drm|web`, `-listen` for the web display, `-config FILE`.

## How to split the work

Use subagents, each on its own branch and its own PR:

1. **Phase 0 script**: alone, first; it gates the rest on the Pi.
2. **Display and UI**: `internal/display` (image and web first, then drm),
   `internal/ui`, `internal/theme`. Other agents wait for the display
   interface; push it early.
3. **Input**: `internal/input`, in parallel, behind the `Action` type that
   the UI agent and this agent agree on first.
4. **mpv**: `internal/mpv`, in parallel; it needs only the display's release
   and take-back calls.
5. **App**: `internal/app` and the command, once 2 to 4 have their
   interfaces.

One coordinator agent keeps the order, owns the interfaces between packages,
reviews each PR against AGENTS.md, and runs the checks before a PR is opened.

## Done means

- The phase 0 script and its config example, checked with ShellCheck.
- On a laptop: `go run ./cmd/iglo-home -display web` shows the home screen in
  a browser, the keyboard moves the focus, Settings opens, and the
  development entry plays a file with a local mpv and comes back.
- `cmd/drmtest` and `cmd/cectest` for Nick to run on the Pi.
- `go test -race ./...`, `go vet`, `gofmt` and the arm64 build pass, with
  golden image tests for the home screen.
- Each PR says what was tested and what wasn't. Nothing tried on the Pi is
  claimed as working.
- Nothing is merged by an agent. Nick merges.
