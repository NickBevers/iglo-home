# iglo-home

The TV app of [Iglo-OS](https://github.com/NickBevers/iglo-os): one home
screen on a Raspberry Pi 4 for films and series (Jellyfin), music
([iglo-music](https://github.com/NickBevers/iglo-music)) and games
(Moonlight). It replaces Kodi. See [docs/plan.md](docs/plan.md).

## Development preview

```sh
go run ./cmd/iglo-home -display web
```

Open `http://127.0.0.1:8080`. Use Left and Right to move through the home
tiles, Enter to open one, and Backspace or Escape to return. Use `-listen`
to choose a different loopback address or port.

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
