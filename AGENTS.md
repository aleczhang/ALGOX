# Notes for coding agents

How to change ALGOX. The product's front door — what it is, what it does, how to
run it — is [README.md](README.md); the documentation is mapped in
[docs/README.md](docs/README.md). Keep product facts out of this page and coding
rules out of that one.

## Subsystem design and review

Before changing a documented subsystem, read its
[design reference](docs/subsystems/README.md) and verify the linked source.
When preparing or reviewing a change, follow the same page's rules for
updating the reference and describing the change.

## Code standards

Write and review changes against the [code standards](docs/code-standards.md).

## Ideas

An idea that isn't decided yet goes in the [ideas pool](docs/product/backlog.md),
one row with why it is worth doing and what is already known about it. It is
written into the design that owns the behaviour only once it is decided — don't
grow a phase page a list of "maybe later".

## Lessons

Before changing code, read [LESSONS.md](LESSONS.md): what earlier work got
wrong and the rule that would have caught it. Add an entry when a review or
a bug finds such a mistake.

## Layout

| Path | What it holds |
| --- | --- |
| `main.go` | Where the binary starts; calls `internal/cli.Main`. Nothing else. |
| `internal/cli` | The commands: `algox` / `algox app` (desktop), `algox web`, `algox version`. |
| `internal/gui` | The Wails app (`app.go`), the page's handler and JSON API (`api.go`), Browser access (`apppage.go`, `guard.go`), `algox web` (`web.go`). |
| `internal/gui/assets` | The page: plain HTML/CSS/JS, embedded, no bundler. `pages/` holds one script per page; `store.js` is the pages' data, through `/api/*`. |
| `internal/catalog` | The platforms' own catalogues (titles, difficulties, contests, tags) as one read-through resolver, kept in the data folder for seven days: the plan's lookups, its gap filling, and the AtCoder sync's resources all go through it. |
| `internal/settings` | `settings.json`. |
| `internal/seed` | `algox seed`: demo data in a folder of its own, never the real data folder. |
| `internal/source/codeforces` | Codeforces sync: API client (2 s pace, one retry after 5 s), submissions to a `store.Batch`. |
| `internal/source/luogu` | Luogu sync through the site's own page JSON (1 s pace): records, tags, the enums in `/_lfe/config`. Needs the user's session cookie, kept in `luogu-cookie.json` (0600), never in the database. |
| `internal/source/atcoder` | AtCoder sync through AtCoder Problems (1 s pace, one retry after 5 s): submissions, and names, contests and difficulties fetched only when new. |
| `internal/store` | `algox.db` (SQLite): tables in `migrations/`, the only code that opens the file; also the review queue's schedule (`schedule.go`, `review.go`). |
| `internal/appdir` | algox's data folder and atomic file writes. |
| `build/` | Wails packaging per platform (icons, manifests, installers). |
| `docs/` | The documentation map is [`docs/README.md`](docs/README.md): code standards, subsystem references, and product designs (`docs/product/`). |
| `tools/levelcal/` | The eight difficulty levels' CF and AtCoder bands, fitted against Luogu's own labels: `crawl.py` fetches, `fit.py` prints the bands and their agreement rate. See its README before touching a `Level()`. |

## Commands

```
go test ./...                    # every test
go build -o bin/algox.exe .      # the desktop app (Windows)
go build -tags nogui -o bin/algox .   # no desktop: `algox web` only
./bin/algox web --port 18420     # the page in a browser
./bin/algox seed                 # demo data in <temp>/algox-demo; prints how to open it
./bin/algox seed --clear         # remove that demo algox.db
python3 tools/levelcal/fit.py    # refit the CF/AtCoder difficulty bands (slow; see its README)
wails3 dev                       # desktop app, rebuilt on change
wails3 package                   # installer for this OS
```

Data lives in `$ALGOX_HOME`, else the user's config folder's `algox`.
Tests set `ALGOX_HOME` to a temp folder; never touch the real one.
