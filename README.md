# ALGOX

One student's competitive-programming practice in one place: every problem and
submission from Codeforces, AtCoder and 洛谷, the reason each one went wrong, and
a spaced queue for the ones that should come back.

A desktop app (Wails v3) whose page also opens in a browser. Single machine, no
account, no cloud: one SQLite file.

## What it does

**Brings the history in.** Codeforces, AtCoder and 洛谷 sync an account's
submissions and keep syncing them incrementally — a second sync reads only what
is new. 洛谷 needs the user's session cookie (kept in a file of its own, never in
the database). A problem can also be added by hand from its link.

**Says what needs explaining.** 待复盘 holds the problems nothing has explained
yet: not passed, or passed only after a struggle — three or more rejected
submissions before the first AC, or the editorial was read. A first-try pass
stays out. On a problem's page you write the cause, the notes and the code, and
see how many attempts it took.

**Brings back what should be remembered.** 复习 is a spaced queue of problems
that are accepted **and** explained — the cause is the ticket. Each answer
(忘了 / 勉强 / 记得) moves the interval 1 → 2 → 4 → … → 60 days, after which the
problem is mastered and stops coming back. Anything can be taken out of the
review work by hand, and a whole difficulty band can be left alone in Settings.

**Plans what comes next.** 计划 is a list of problems to do that haven't been
attempted yet, added from pasted links or `platform id`; it leaves the moment a
submission arrives. Titles, difficulties and tags come from each platform's own
catalogue, kept for seven days, refillable one problem at a time.

**Shows the shape of it.** Stats draws twelve weeks of activity, problems and
pass rate by platform, pass rate by difficulty, verdicts and causes.

Difficulties are eight levels — 洛谷's own — and Codeforces and AtCoder ratings
are mapped onto them by bands fitted against 洛谷's labels
([tools/levelcal](tools/levelcal/README.md)). Every level is painted 洛谷's
colour, applied as solid labels.

## Run it

```
go build -tags nogui -o bin/algox .   # no desktop: `algox web` only
./bin/algox web --port 18420          # then open the link it prints

go build -o bin/algox.exe .           # the desktop app (Windows)
wails3 dev                            # desktop app, rebuilt on change
wails3 package                        # installer for this OS

./bin/algox seed                      # demo data in <temp>/algox-demo; prints how to open it
go test ./...                         # every test
```

In the desktop app, Settings › Browser access opens the same page to this
computer or the local network, with a key in the link.

Data lives in `$ALGOX_HOME`, else the user's config folder's `algox`:
`algox.db`, `settings.json`, the browser-access file, the 洛谷 cookie and one
cached catalogue per platform.

## Read more

| Where | What |
| --- | --- |
| [docs/README.md](docs/README.md) | How the documentation is organised, and where each behaviour is described |
| [docs/product/](docs/product/) | The product designs, by subject: the model (tables, states, levels), the pages, where the data comes from, what to practise next |
| [docs/subsystems/](docs/subsystems/) | How the code keeps those designs: the window and its API, the database |
| [docs/code-standards.md](docs/code-standards.md) | How code is written here |
| [LESSONS.md](LESSONS.md) | What earlier work got wrong, and the rule that would have caught it |
| [AGENTS.md](AGENTS.md) | For coding agents: layout, commands, and what a change has to carry |

**README and AGENTS.md are not the same document.** This page is the front door:
what ALGOX is, what it does, how to run it, where to read further — written for
a person who just arrived. AGENTS.md is the workshop floor: the rules for
changing the code, the layout to work within, and the commands to check a change
with. Product facts belong here and in `docs/product/`; coding rules belong
there. Neither should grow a copy of the other.
