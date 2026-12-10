# Working on iglo-home

Iglo-home is a companion of [Iglo-OS](https://github.com/NickBevers/iglo-os).
Its rules hold here too, where they apply. [docs/plan.md](docs/plan.md) says
what the parts are and why. [PROMPT.md](PROMPT.md) is the brief for the work
that is next.

## The shape

- `cmd/iglo-home`: the program. Linux arm64 on the Pi; it also runs on a
  laptop with the development display.
- `internal/display`: where frames go. One interface, three backends:
  `drm` (the TV, through `/dev/dri`), `web` (a browser window on a laptop,
  for development) and `image` (frames in memory, for tests).
- `internal/ui`: drawing (text, images, rectangles, focus), layout, widgets
  (rows of posters, lists, grids, dialogs).
- `internal/theme`: every colour, font size, spacing and animation time, in
  one place. Code never holds a colour of its own. Skins come later from this.
- `internal/input`: one stream of actions (up, down, left, right, ok, back,
  home, play/pause, and so on) from CEC, evdev, the development keyboard and
  the phone.
- `internal/app`: the screens and the state between them.
- `internal/jellyfin`: the Jellyfin client.
- `internal/mpv`: starting mpv and driving it over its JSON IPC socket.
- `internal/music`: the client of iglo-music, with the types of
  `github.com/NickBevers/iglo-music/api`.
- `internal/games`: Wolf's apps and starting Moonlight.
- `internal/phone`: the phone page, embedded.
- `scripts/phase0`: the platform test on the Pi.
- `deploy/`: units and the install script for Raspberry Pi OS Lite.

## Rules

- No cgo. One static binary: `CGO_ENABLED=0 GOOS=linux GOARCH=arm64`. mpv
  and Moonlight are programs we start, not libraries. CI checks it.
- Standard library first. Allowed so far: `golang.org/x/sys` (ioctls for DRM,
  CEC and evdev) and `golang.org/x/image` (fonts, image scaling). Each other
  dependency needs a reason in the PR and a free, open source license.
- Keep it light: it runs on a Pi 4. Draw only what changed. Measure memory
  and CPU before and after a change that could grow them, and write the
  numbers in the PR.
- Check an API, an event name or a file format against the source of the
  version we use, never from memory: Jellyfin against the version Iglo-OS
  installs (`/System/Info/Public` says it), mpv and Moonlight against the
  versions Raspberry Pi OS Lite ships, ioctls against the kernel headers of
  its kernel. Write the version and the date in the code comment.
- Tokens of Jellyfin and iglo-music never go to logs, to the phone page or to
  a file in git. Saved ones are 0600.
- Write state files only when the state changed, and atomically.
- Every request of the phone page that changes something needs
  `X-Iglo-Request: 1`.
- Tests use fakes: an `httptest` Jellyfin, a fake mpv on a socket, the image
  display, an injected clock. A test that needs a device skips without it.
- Checks: `gofmt -l .`, `go vet ./...`, `go test -race ./...` and the arm64
  build. CI runs them on every PR.

## Private modules

iglo-music is a private repository for now. To import its `api` package,
set `GOPRIVATE=github.com/NickBevers/*` and use git credentials that can
read it. CI needs the same; until that is set up, `internal/music` waits or
the repositories go public.

## Writing and Git

- No dashes as punctuation, short sentences, plain words. That covers code
  comments, docs, commits, PR descriptions and every text on the screen.
- Commits: `type(scope): what changed`, with a body that says why. No Claude
  or Codex attribution.
- One branch and one PR per topic. Say in the PR what it builds on, what was
  tested and what wasn't. Nick merges: open the PR and stop there.
