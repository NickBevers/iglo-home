# Plan

Iglo-home is the TV app of [Iglo-OS](https://github.com/NickBevers/iglo-os):
one home screen on the Raspberry Pi 4 for films and series, music and games.
It replaces Kodi and LibreELEC. It is written in Go, and it is light enough
that the Pi does nothing else.

## Why not Kodi

Kodi works, but its Jellyfin add-on is slow to browse, it keeps a second copy
of the library, and its look can't be made our own. Iglo-home talks to
Jellyfin and iglo-music directly and only shows what this house uses.

## The parts

```
Raspberry Pi 4, Raspberry Pi OS Lite (64-bit)
┌──────────────────────────────────────────────────────────────┐
│ iglo-home (Go)                                               │
│   home screen, browsing, settings      ── draws on DRM/KMS   │
│   input: TV remote (CEC), controller, keyboard, phone        │
│   ├─ Films and series ──▶ Jellyfin API     plays with  mpv   │
│   ├─ Music            ──▶ iglo-music-player (own service)    │
│   └─ Games            ──▶ Moonlight        to Wolf on Iglo   │
└──────────────────────────────────────────────────────────────┘
```

- **iglo-home** is one Go program, started by systemd at boot, full screen on
  the TV through DRM/KMS. No X, no Wayland, no browser.
- **mpv plays video.** Hardware HEVC, HDR10, subtitles with libass, and audio
  passthrough are years of work that mpv and FFmpeg have done. Iglo-home
  starts mpv for a video and drives it over its JSON socket (seek, pause,
  tracks, its OSD). It uses no cgo: mpv is a process, not a library.
- **iglo-music-player** stays its own service, from the iglo-music repository,
  so music keeps playing and the phone can start it when the screen is off or
  shows something else. Iglo-home's Music screen uses its control API.
- **Moonlight** streams games from Wolf on Iglo-OS. Iglo-home starts it and
  takes the screen back when it exits.

### The screen

Iglo-home holds the screen while it shows its menus. When mpv or Moonlight
plays, iglo-home lets go of the screen and starts it; when it exits, iglo-home
takes the screen back. Moonlight has no window of its own on the TV. The last
menu page stays until the first video, and iglo-home draws the PIN to pair.
The player's own controls are mpv's OSD, drawn by
iglo-home through mpv's overlay commands, so they look like the rest.

The menus draw at 1920 by 1080 in Go into a buffer that the display scales to
the TV mode. Text uses an embedded open font. The video mode only changes for
playback: mpv starts at the mode of the video (4K, 24p when the film is 24p),
and the menus come back at their own.

### Input

- **TV remote over HDMI-CEC**, through the kernel's `/dev/cec0`, in pure Go.
- **Controllers and keyboards** through evdev (`/dev/input`), also the
  8BitDo.
- **The phone** through a small web page that iglo-home serves on the home
  network: a remote, search with the phone's keyboard, and the music screen.

### Jellyfin

- Sign in with Jellyfin's **Quick Connect**: the TV shows a code, the phone
  approves it. No password typed with a remote.
- Home: continue watching, next up, recently added, per library.
- Series, seasons and episodes, films, anime, search.
- Plays direct when the Pi decodes the file; Jellyfin transcodes what it
  can't, like 10-bit H.264. The Pi says what it decodes in the device
  profile that Jellyfin's PlaybackInfo takes.
- Reports progress and played state back, so the phone and the PC see where
  you are.
- Audio and subtitle choices per library: Japanese audio with English
  subtitles for anime, the original audio for the rest.

### Iglo Video

Iglo-OS has its own video service, Iglo Video, which can replace Jellyfin
for the Pi later. It is a second provider behind the same screens. The
config picks one, and Jellyfin stays the default.

- `internal/video` is what the screens need from a provider. The Jellyfin
  client and `internal/iglovideo` both provide it.
- The TV pairs with a six digit code that the manager approves, instead
  of Quick Connect. The device credential is saved like the Jellyfin
  session.
- It trusts only the Iglo root from the config, checked against its
  fingerprint. mpv gets the same root with `--tls-ca-file`.
- With a saved Jellyfin sign in, the TV uses its Pi direct play profile
  to decide when to fall back. Jellyfin needs a unique title match.
  Without fallback, mpv can still try formats outside that profile.
  The TV blocks H.264 above 8 bit or 1920 by 1088 in either mode.
- Match by provider ID first, then by exact title and year. Episodes
  also need the same series name, season number and episode number for
  a title match.
- Jellyfin saves fallback resume positions. Iglo Video gets a watched
  mark when playback meets its watched rule.
- The contract is `docs/video/api-v1.md` in Iglo-OS. Changes to it go
  through Iglo-OS.

### Music

The Music screen browses through the library service of iglo-music and plays
on iglo-music-player: artists, albums, genres, playlists, search, the queue
with shuffle and repeat, and now playing with the cover. A visualiser comes
later.

### Games

A Games tile lists the apps of Wolf and starts Moonlight on one. HEVC, as the
Pi tests showed (about 5 ms to decode, against 55 ms for H.264).

### Iglo-OS

- Iglo-home finds Iglo-OS on the network with mDNS (Iglo-OS has `iglo-mdns`),
  or takes its address in settings.
- Later: Iglo-OS shows the Pi on its Health page, and updates iglo-home.

## Phase 0: does the Pi play as well as with LibreELEC

The Pi passed its tests on LibreELEC 12.2.1 on 1 November 2026. Raspberry Pi
OS with mpv must pass the same before any UI is built. If it doesn't,
iglo-home stops here and Kodi stays.

On a spare SD card, so LibreELEC stays as it is:

1. HEVC 4K HDR10 in hardware, with the TV showing HDR.
2. 24p films at a 24 Hz mode, at 1080p and 2160p.
3. 4K60 with the LG's Deep Colour on.
4. Audio passthrough to the LG: Dolby Digital, DD+ and TrueHD (no DTS on
   this TV).
5. ASS subtitles of anime, styled.
6. A 10-bit H.264 file through a Jellyfin transcode.
7. CEC: the remote's arrows, OK and back reach a test program.
8. Moonlight to Wolf in HEVC at 1080p60.

A script in iglo-home runs what it can by itself and asks for what needs eyes
on the TV, like the Pi test runner in home-setup did.

## Order of work

0. The platform test above.
1. The shell: DRM, fonts, input (CEC, evdev, keyboard), a home screen, start
   mpv on a file and come back.
2. Jellyfin: Quick Connect, home rows, browsing, playback with resume and
   progress, track choices.
3. Music, on iglo-music-player.
4. Games, with Moonlight.
5. The phone page.
6. Install and update: a script for Raspberry Pi OS Lite, systemd units, and a
   read-only root so a power cut can't break the card.
7. [Shared Pi test](pi-test.md) with Iglo Music, the TV, and the phone.

## Choices

- **Go, standard library first**, with `golang.org/x/image` for fonts. Each
  dependency needs a reason and a free license.
- **No cgo.** One static binary. mpv and Moonlight are programs it starts.
- **Raspberry Pi OS Lite**, because it has the FFmpeg and mpv with the Pi's
  hardware decoders and the kernel's CEC driver. LibreELEC has no mpv.
- **The files and Jellyfin are the truth.** Iglo-home keeps settings and a
  cache only.

## Later

After the order of work above, in no fixed order yet:

- **[OLED care](oled-care.md).** Dim the idle TV interface while keeping the HDMI signal active.

- **TV Music Queue and Library.** Bring the artwork, typography and visual
  hierarchy of Now Playing into the Queue and Library screens. Keep list
  editing and album browsing comfortable with the TV remote.

- **Add-ons.** Other programs that add a tile or a screen, like a weather
  view or a camera feed. Go has no safe way to load code into a running
  program, so an add-on is its own process that iglo-home talks to over a
  small local API, and that it can stop when it misbehaves.
- **Skins.** Colours, fonts, spacing and layouts from a theme file, not from
  the code. The menus are drawn by iglo-home, so a theme is a set of values
  they read. Phase 1 keeps all of those in one place for that reason.
- **Live TV.** Jellyfin has live TV and recordings, from a tuner or an IPTV
  list. Iglo-home shows its guide and channels through the Jellyfin API, and
  mpv plays them, like a film.
- **Its own library cache.** A copy of what it shows from Jellyfin and
  iglo-music on the Pi, so browsing is instant and works while Iglo-OS
  restarts. Jellyfin stays the truth: the cache follows its changes and can
  always be thrown away.
- **Managing the library from the TV.** Fix a wrong match, choose artwork,
  refresh a series, mark watched, through the Jellyfin API. Jellyfin's web
  app keeps the rest, like adding libraries and users.

## Risks

- **HDR and mode switching on DRM.** The biggest open question; phase 0
  answers it.
- **CEC** differs per TV. The LG C5 is the only one that counts.
- **Drawing menus in Go without the GPU.** Fine for lists and covers at
  1080p if only what changes is drawn again. Measure in phase 1; if it is
  too slow, draw with OpenGL ES through a small C layer, which ends the no
  cgo rule.
