# Game checkpoints and events on the TV

The full plan lives in iglo-games, in `docs/game-checkpoints-events.md`, based on `main`. The store, the routes, the in-game menu and the event adapters all run on the Gaming host. The menu is drawn inside the stream. This file covers only the Iglo Home parts.

Build on `feat/native-retro-games`, the branch the TV runs. Work in a fresh worktree, because Codex works in the checkout.

## Continue from
1. Starting a game that has checkpoints opens a short list: the in-game save (default, a plain OK starts it), the newest auto checkpoint, then manual ones by name and time.
2. The list comes from `GET /games/{id}/checkpoints`. A chosen checkpoint goes in `checkpoint_id` on `POST /launches`.

## Events
3. Events cover Pokémon, Super Mario Advance 4 and Animal Crossing (GameCube). An Events entry on the game's page, shown only when `GET /games/{id}/events` lists any.
4. Pick an event, show the preview from `POST /games/{id}/events/{eid}/preview`, confirm, then apply with the preview digest.
5. After an apply, a note says where to collect the gift in game. A busy session or a duplicate gift shows the catalog's error text.
6. A Save backups entry lists `GET /games/{id}/save-backups` and can restore one, with a confirm.

## Fallback for the in-game menu
7. Only if the menu in the stream can't work: catch the chord (hold Select, press R) in `withMoonlight`, keep the Wolf session alive while Moonlight closes, show the menu here, then reconnect. Check Wolf facb8e0 and Moonlight 6.2.0 first.

## Checks
8. Tests with a fake catalog for every route, the screens on the image display, and the chord with a fake clock if the fallback is built.
9. Live run on the TV with the LG remote and the 8BitDo.
