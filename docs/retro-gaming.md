# Native TV Games

## TV flow

1. Open Games on Recently played, with the consoles one press Down. Left and Right browse a row. Up returns to the row above, and from the first row to Search. Both rows keep their place, also after a game. With nothing played yet the page opens on the consoles.
2. Browse the games of a console by category, in rows of seven box art tiles, with the title and the scene of the selected game above them. See [Categories and versions](#categories-and-versions). A game without art shows its name. The next games load by themselves when the selection comes within three rows of the end, one part at a time. After an error the last tile tries again. The count comes from the category, or from the list of consoles when there are none. Only the rows near the screen ask for art, and a request ends when its game scrolls away. Search from a console to filter it, or from the start page to search all games. The matches appear under the keyboard while typing. The keyboard keeps the focus until Down on its last row, Right at the end of a row or the Search key leads to them. A new letter drops the matches and cancels the request for the old query. Back returns from a match to the keyboard.
3. Press OK on a game to start it. Preserve its game ID, current focus, search query and scroll. Feed the selected game to the server launcher, then give Moonlight the TV for the stream.
4. Press Plus and Minus together in RetroArch to quit the whole game and flush normal saves. After the stream ends, restore the selected tile or search result. Back from search returns to its source, Back from the games of a console returns to its categories and then to the start page, and Back from there returns to the dashboard. Test the TV remote and the 8BitDo from the couch.

Recently played shows box art in the order in which the games were last started on this TV. A game shows once for its main save and once for its event save. When both are there, each tile names its save. The consoles wait one second for this list. After that they show first, and the games come in above them without moving the focus. OK opens the page of that game. Its last card, **Remove**, asks first and keeps every save and checkpoint.

`internal/ui/gamepage` draws the page of one game, its checkpoints, its save backups and their questions. It takes over the scene and the box art of the page before, and builds what is missing beside the page. The page shows at once with **Start** in focus. The other cards come in when the service answers and never move the focus. **Start** plays the in-game save, or the event save on the page of the event save, and the card says which one. The page always waits for OK. It then says "Starting" until the stream or an error comes. A key from before a card or question was on screen does nothing. After a game the page is back at once. The reservation is cancelled beside it, and the next start waits for that, three seconds at most. A restore or a removal opens with **Cancel** in focus.

`internal/ui/gamehome` draws the page over a scene from `internal/ui/gamescene`. A console has its own scene and colours. A game uses the scene of its console in the colours of its box art. The scene follows a tap within half a second, and a new tap takes over from a change that still runs. With Animated background off the scene stands still and switches in one step.

### Categories and versions

A console opens on the names of its categories. Left and Right change the category at once, Down leads to its games and Back returns to the names. The app keeps the category of each console and the place in each category until it restarts. A console with one category opens on its games. When the service says that its list has changed, the app opens the console again, at the same category and game when they are still there. **Surprise me**, above the names, opens the page of a random game from the category and starts nothing. In a list of more than 70 games a held Up or Down goes on by letter after a few rows.

One entry can stand for several files of a game, and each file has its own saves. The page asks the service which file to offer first and takes no Start before that. Without an answer it offers Retry. After a game, a restore or an event it asks again, and says nothing about saves until then. The service offers the version that the player chose, or else the one with the newest save, or else the default. The button below the title leads to all versions. OK there chooses one and starts nothing. Every start, checkpoint, event, backup and entry in Recently played uses the ID of that one file. The page says when the save is in another version, and when the saves could not be read.

**Game autosave** saves a checkpoint every minute. GameCube has no checkpoints. A game resumed from a checkpoint always keeps saving, also with the setting off.

## Boundaries

Iglo Home owns the native TV interface and navigation. A standalone iglo-games Go service owns the game catalog, launch API, emulator selection and save profile conventions. Iglo-OS installs and manages the service, mounts the library and provisions TV access. Wolf streams video and presents virtual input. Moonlight keeps hardware decoding on the Pi. Keep the existing paired Retro games app accessible during rollout. Build the first direct-launch path for GBA before adding other consoles.

## TV API

iglo-games serves the TV API over HTTPS with an Iglo-OS CA trusted by the TV, either directly or through an Iglo-OS managed reverse proxy. Start with a separately provisioned per-TV bearer restricted to this API. Pairing UX and automatic provisioning can follow. Keep Manager administrator credentials, host paths and the Wolf control socket out of the TV API. Use the existing Iglo-OS catalog and cover resolver as migration inputs. Settle ownership of the shared scanner and artwork code in iglo-games before enabling a second implementation in production.

Use base path `/api/gaming/tv/v1`. List systems with `GET /systems`, returning `{"systems":[{"id":"gba","label":"Game Boy Advance","count":24}]}`. Browse and search with `GET /games?system=gba&q=emerald&cursor=...`, returning `{"games":[{"id":"opaque","system_id":"gba","title":"Pokémon Emerald","has_cover":true}],"next_cursor":"opaque"}`. An omitted system searches across consoles and an omitted query browses. Sort consistently, bound result size and keep IDs stable across refresh. Fetch one cover with `GET /games/{id}/cover`. A missing cover returns 404.

The TV asks for `GET /games?grouped=1`, `/systems/{id}/categories`, `/games/{id}/versions` and `/random` first. An older service answers 404 or leaves `"grouped":true` out. Then the TV shows one list with an entry for each file. The routes are in the iglo-games PLAN.md.

Read `GET /recent` to show the last 20 entries for this TV. It returns the same game objects as `GET /games`, newest first, without a cursor. An event save entry also has `"save":"event"`. Only the host records a start. `DELETE /recent/{id}` removes the main entry and `?save=event` the event entry. Both answer 204. Older services can return 404.

Prepare a game with `POST /launches` and JSON `{"game_id":"opaque","request_id":"client-generated"}`. On success return `{"id":"launch-id","app":"Iglo game session"}`. Use `DELETE /launches/{id}` after Moonlight exits or a launch fails. The host checks the launch ID and TV before it releases the reservation or closes that game. The TV can repeat this request after a temporary failure. Use stable non-secret error codes for offline host, busy session, missing game, unsupported console and missing core. A running session remains protected from a second writer.

The host launcher resolves the game ID against the library and invokes a fixed emulator command with typed arguments. Design the claim and stream lifecycle against the pinned Wolf build. A prepared launch must be short-lived, idempotent on retry, tied to the paired TV and claimable only once. The existing app, saves and profile remain usable. Verify a clean launch and exit on Wolf before making the TV flow the default.

## Implementation and verification

1. Implement the native catalog UI against a typed provider and a fixture. Verify console browsing, live search, empty views, Back and focus restoration with the browser display and unit tests.
2. Implement the HTTPS provider client and configure it without requiring changes to existing TV setups. Test request encoding, authentication, cancellation, server errors and missing artwork against a fake server.
3. Start the iglo-games service in an isolated local draft. Implement the scoped game API and a testable GBA launch lifecycle. Verify the pinned Wolf runner and session ownership. Create an Iglo-OS integration plan for install, updates, logs, backups and provisioning. Keep ROM files read-only and preserve the current RetroArch profile and controller mappings.
4. Integrate and test on the Pi with the 8BitDo. Check browsing and search from the couch, launch, sound, input, Plus and Minus, return focus and save persistence after relaunch. Check Moonlight frame pacing, decode and network statistics, and Wolf hardware encoding before considering any streaming-client work.

## Rollout

Keep the existing installation and pairing during development. For the first TV trial, start Gaming in Manager and provision the test Pi with `games.url`, `games.ca_file` and a private `games.token_file`. Keep `games.host` as the existing Wolf streaming address. Add a dedicated install or update flow in Iglo-OS after the runner is proven. When enabling the split for real installs, pick a single catalog implementation and have Manager reuse it or its shared package. Keep layout and input independent of whether the service is hosted beside Wolf or behind the Manager.

Return JSON errors with a stable `error` field. Coordinate `host_offline`, `session_busy`, `game_missing`, `unsupported_console` and `core_missing` across repos. Show an actionable state when the configured service is offline and keep the existing Retro games route available as a fallback. Avoid asking devices to pair with Wolf again just because the game catalog changes.

For the TV acceptance run, start one GBA game, create an in-game save, exit with Plus and Minus, check that the stream ends and the page of the game returns with its start in focus, then relaunch and load the save. Repeat from a typed search and a scrolled console list. Verify Back from the grid and search without launching a stream. On a longer play run, record the Pi decoder and network timings, dropped frames and the active hardware encoder in Wolf. Check that the browsing UI remains fast with a large catalog separately from streaming performance.
