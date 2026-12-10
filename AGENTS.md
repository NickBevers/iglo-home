# Working on iglo-home

Iglo-home is a companion of [Iglo-OS](https://github.com/NickBevers/iglo-os).
Its rules hold here too, where they apply. [docs/plan.md](docs/plan.md) says
what the parts are and why.

## The shape

Nothing is built yet. The plan says the parts and the order.

## Rules

- Standard library first. Each dependency needs a reason in the PR, and a
  license that is free and open source.
- No cgo. mpv and Moonlight are programs we start, not libraries.
- Keep it light: it runs on a Pi 4. Measure memory and CPU before and after a
  change that could grow them.
- Write state files only when the state changed, and atomically.
- Tokens of Jellyfin never go to logs or to the phone page.
- Checks: `gofmt -l .`, `go vet ./...` and `go test -race ./...`.

## Writing and Git

- No dashes as punctuation, short sentences, plain words. That covers code
  comments, docs, commits and PR descriptions.
- Commits: `type(scope): what changed`, with a body that says why. No Claude
  attribution.
- One branch and one PR per topic. Nick merges.
