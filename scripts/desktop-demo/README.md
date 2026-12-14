# Show Iglo Home on a computer

From the repository root, run:

```sh
./scripts/demo-tv
```

The launcher fetches the latest merged Iglo Home revision from GitHub and builds it for your computer. It then
opens the native 1920 × 1080 frames in Firefox or your default browser.
Keep Terminal open while presenting. Press Ctrl-C to stop. Use the
browser’s full-screen mode to hide its toolbar.

The first run needs Git, Go, Python 3, curl, and access to the private
Iglo Music Go module. The launcher caches binaries by commit. When GitHub
is unavailable, it uses the last fetched `origin/main` revision. If
that revision still needs a build, Go also needs its dependencies available.
Set `IGLO_TV_REVISION` to a locally available commit or branch when you want
to demonstrate a specific Pi build or preview a change.

- Arrow keys move focus. Enter opens the selection. Escape goes back.
  Home returns to the dashboard. Type directly on the Search screen.
- Open Films and series to show the three shelves, the category rail,
  film details, a show with two seasons, and search. Search for `forest`
  to see both a series and episodes.
- Open Music to show Quick picks, All albums, Artists, Genres, and
  Playlists. Pick a track to open Now playing. Queue supports Shuffle,
  Repeat, and track actions.
- The sample libraries run on loopback with fresh state each time. The
  sample player simulates playback controls silently. Sample video
  streaming, real phone pairing, and HDMI hardware are outside this demo.
- For a real local clip, use `./scripts/demo-tv --clip /path/to/clip.mkv`
  with mpv installed. Press F10 on the dashboard. To use live providers
  instead of the samples, pass a separate desktop configuration via
  `--config /path/to/demo-config.json`.
