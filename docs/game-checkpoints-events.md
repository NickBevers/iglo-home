# Game checkpoints and events on the TV

The full plan lives in iglo-games, in `docs/game-checkpoints-events.md`, based on `main`. The store, the routes, the in-game menu and the event adapters all run on the Gaming host. The menu is drawn inside the stream. This file covers only the Iglo Home parts.

Build on `feat/native-retro-games`, the branch the TV runs. Work in a fresh worktree, because Codex works in the checkout.

## Continue from
1. Starting a game that has checkpoints opens a short list: the in-game save (default, a plain OK starts it), the newest auto checkpoint, then manual ones by name and time.
2. The list comes from `GET /games/{id}/checkpoints`. A chosen checkpoint goes in `checkpoint_id` on `POST /launches`.

The list also holds Events and Save backups when there are any. The catalog gets 2 seconds to answer, behind the usual loading page, where Back and Home cancel. Back also cancels while the session is prepared, until Moonlight takes the screen. With nothing to show, or no answer, the game then starts. A launch sends `auto_save` when Game autosave is on, except for GameCube. A launch from a checkpoint always sends it, so a resumed game keeps saving even with the setting off. Checkpoints that no longer fit the emulator are left out.

Events change a copy of the main save, the event save. When it exists the list shows Event save right after In-game save. It opens a list of its own checkpoints, or starts directly when it has none. Checkpoints of one save are never used with the other. Save backups belong to the event save.

## Events
3. Events cover Pokémon, Super Mario Advance 4 and Animal Crossing (GameCube). An Events entry in the game's start list, shown only when `GET /games/{id}/events` lists any.
4. Pick an event, show the preview from `POST /games/{id}/events/{eid}/preview`, confirm, then apply with the preview digest.
5. After an apply, a dialog says where to collect the gift in game. A busy session or a duplicate gift shows the catalog's error text.
6. A Save backups entry lists `GET /games/{id}/save-backups` and can restore one, with a confirm.

The approved design is [design/pokemon-events.html](design/pokemon-events.html). `internal/ui/eventscene` draws it. The animation waits at 87% until the catalog confirms the change. With Animated background off, the scene stands still and an apply shows only its bar.

An event can have a `group`: `tickets`, `pokemon` or `eggs`. Any other value counts as no group. With more than one group the page shows tabs, and events without a group are under Other. Up from the cards reaches the tabs, and Up again the header. Each group keeps its place. Event Pokémon have a meadow and eggs a cottage. The evening of a meadow follows from the last word of the event id, in `internal/ui/eventscene/land.go`.

## Fallback for the in-game menu
7. Only if the menu in the stream can't work: catch the chord (hold Select, press R) in `withMoonlight`, keep the Wolf session alive while Moonlight closes, show the menu here, then reconnect. Check Wolf facb8e0 and Moonlight 6.2.0 first.

## Checks
8. Tests with a fake catalog for every route, the screens on the image display, and the chord with a fake clock if the fallback is built.
9. Live run on the TV with the LG remote and the 8BitDo.

## Known limits
- Back ends a start until the first picture of the game. After that Home, Stop and Back on the TV remote end it. On a controller Home has to be held for a second. When Moonlight gives no picture within 90 seconds, the TV says so. A failure that the log names ends it after 2 seconds. What only Moonlight's own window would say, such as another app that is still open, takes the full 90 seconds, because that window is not on the TV. All of this needs the log of Moonlight in English. Without it, Back stops working after 5 seconds and there is no limit.
