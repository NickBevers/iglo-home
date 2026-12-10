# iglo-home

The TV app of [Iglo-OS](https://github.com/NickBevers/iglo-os): one home
screen on a Raspberry Pi 4 for films and series (Jellyfin), music
([iglo-music](https://github.com/NickBevers/iglo-music)) and games
(Moonlight). It replaces Kodi. See [docs/plan.md](docs/plan.md).

## Development preview

```sh
go run ./cmd/iglo-home -display web
```

Open `http://127.0.0.1:8080`. Use `-listen` to choose a different loopback
address or port.

The home screen has a rail of destinations on the left. Each shows its state
in this build, and the section beside the rail says what it holds. The top
left says where you are. The bottom row shows only the keys that do something
on that screen.

| Remote | Web view keyboard | What it does |
| --- | --- | --- |
| Up, Down | Arrow keys | Move along the rail, or through the open section |
| Right, OK | Right arrow, Enter | Open the section, when it has something to choose |
| Left, Back | Left arrow, Backspace, Escape | Close the section and return to the rail |
| Home | Home | Go back to the start from anywhere |

Films and series, Music and Games show what they will hold and the phase
that builds them. Settings opens and shows the build, the display, the input
keys and the services.

The menus draw at 1920 by 1080. The TV backend will scale that to the mode
of the TV.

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
