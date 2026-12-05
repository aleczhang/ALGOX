# Lessons

What merged work got wrong, and the rule that would have caught it. Newest
first. Each entry: the date, what happened (with the commit or issue), and
the rule.

<!-- Example:
## 2025-01-01: a setting saved from the browser bypassed its check
`POST /api/settings` wrote the body without `Settings.Check` (abc1234).
Rule: every write route checks through the package that owns the file.
-->

## 2026-12-02: every AtCoder sync renamed recently submitted problems after their id
A re-sync reads the last three days of submissions again, so those problems are
in the batch. When the sync needed no catalogue it named each problem by its id
(`atcoder.Batch`'s fallback for a problem nobody has stored), and `write` took
any non-empty title as news — so the real title stored at the first import was
replaced by `abc486_a` on the next sync. Ten rows in the student's database lost
their titles this way, while the kept catalogue still had all of them.
Rule: a fallback value is not an update. A field filled with a stand-in on
insert (an id for a title, an id for a contest name) must be ignored by the
upsert that runs on every later import — or the loop of "sync sees the same row
again" erases what a better source once knew.

## 2026-11-30: a queue that mixed "not solved" with "may forget" became a backlog
The review queue admitted anything not accepted, so it filled with problems the
student had never solved — 87 of them in a real database, every one still
unanswered, and none of them from the "learned but may forget" population the
spaced schedule is for. A problem nobody had solved can't be "forgotten": the
first answer can only be 忘了, which repeats 1 day forever, or a manual 记得 that
fakes progress. Meanwhile the accepted problems the student had actually
struggled with (236 of 863 had a failed attempt first) were never queued at all,
because the only rule was the pass/fail bit.
Rule: decide what a list is *for* before deciding what enters it. A spaced
schedule takes what is learned and may be forgotten — so its ticket is evidence
of learning (an explanation the student wrote), not the absence of a result.
Unsolved work needs a retry list, not intervals.

## 2026-11-30: a site's palette is designed for its own label, not for our text
Difficulty levels took Luogu's colours, and Luogu's own values are what
`/_lfe/config` names — pink, orange, gold, green, cyan, blue, purple, lapis.
Painted as 12.5px text on white, five of the eight are under 3:1 (gold is
1.63:1, green 2.27:1): Luogu uses them on tinted labels, at its own sizes.
The five are the same hue at the first lightness that reaches 3:1; the rest are
Luogu's exact values, which already pass. They are printed the way Luogu prints
them — solid fill, white text — which is the same measurement from the other
side (white on a 3:1 fill is 3:1), and the dark theme gets a lifted set of its
own with dark text on it (the hardest level's indigo is 1.1:1 on the dark
ground, so white would be unreadable either way).
Rule: borrowing a colour from another product means measuring it in the place
we put it — contrast against *our* background at *our* text size — not copying
the hex and assuming it carries.

## 2026-11-30: a catalogue's `title` was the entry's heading, not the title
AtCoder problems showed "H. Pac-Takahashi" for abc301_e (reported from a real
sync). `problems.json` has both `title` and `name`: `title` is
`<index>. <name>` for the contest the entry is filed under, and a problem reused
by AtCoder Daily Training is filed under that practice contest — where abc301_e
is its H. The sync stored `title`, so 681 of the 686 AtCoder problems in a real
database carried a letter that was not the problem's. Fixed by reading `name`
(`atcoder.problemTitle`), with migration 008 for what was already stored and the
same rule on the kept catalogue copy, so a refresh can't write one back.
Rule: when a third-party file offers two fields that both look like the thing,
compare them against a known row before choosing — here one `curl | python`
showed `title == problem_index + ". " + name` for all 10,040 entries.

## 2026-11-30: 待复盘 and the review queue are two different sets
Writing the test for "take one problem out of the review work" I assumed a
problem with a cause was in 待复盘. It is the other way round: a cause takes a
problem *out* of 待复盘 (it is no longer unexplained) and *into* the queue (it
is worth revisiting). Only one problem was in both, and the test failed on the
assumption, not the code.
Rule: when a filter, a count and a queue all read `statusOf`, assert each of
them against a problem chosen for that reason — and say in the test which
reason.

## 2026-11-30: the Luogu paging stopped on a page size the site decides
A sync stopped on `page*PageSize >= count` with `PageSize` the constant 20 the
code asked for. The site answers with its own `perPage`; had it changed to 10,
the stop would have fired halfway and records would have vanished from the sync
silently. It reads the response's `perPage` and the collected length now. Found
by re-reading the three syncs for what "incremental" means, together with two
silent wastes: an AtCoder sync downloaded the whole problemset again whenever a
new problem appeared, and a cursor could be overwritten with an older value
(`catalog` reuse, `advances` in `write.go`).
Rule: a loop that stops on a page size, a page number or a count uses the one
the response carries — a constant says what the code assumes, not what the
server sends.

## 2026-11-30: the window could be dragged smaller than any page was laid out for
It opened at 1100×720 and stopped at 720×480, but nothing was ever looked at
below about 1200: the problem list's seven-column table gave its prose column
the same share as a date and a count, so titles wrapped to five lines, and the
filters wrapped wherever they ran out of room — at the default size one chip
sat alone on a line. The window is 1360×860 and stops at 1120×700 now, the
table is `table-layout: fixed` with the title column taking the remainder, and
the filters are three rows that are meant to be three rows (`app.go`,
`app.css`, `pages/problems.js` in the same change).
Rule: every size the window can be dragged to is a size the page is looked at;
choose the minimum from a page that has to fit in it, not from what feels small.

## 2026-11-26: the CF and AtCoder bands were a guess, and 38% of AtCoder was "NOI+"
The eight levels are Luogu's own, but the other two scales were banded by
hand: AtCoder's cut was "Codeforces rating minus 600" (400, 600, … 1800), and
CF's was hardcoded to round numbers. Nothing checked either against Luogu,
which already labels the 8304 AtCoder and 11139 Codeforces problems it
mirrors. Joined by problem id, the old bands agreed with Luogu's own label
37% (AtCoder) and 29% (CF) of the time, and put 37.7% / 23.1% of each
platform's problems in the top level, with ABC E and F and every ARC problem
at 8; the fitted bands agree 75% and 65% (`004_atcoder_levels.sql`,
`005_codeforces_levels.sql`, docs/product/model.md).
Rule: a conversion between two scales is a claim about data — fit it against
the target scale's own labels, and write the disagreement rate next to it.

## 2026-11-26: the Mac app's top bars dragged nothing and a double-click did not zoom
The bars carried `--wails-draggable: drag`, but the page never loaded
`/wails/runtime.js`, and that script is the only thing that reads the
property: it sends `wails:drag` and `wails:drag:doubleclick`, which Wails
needs to start the drag and to zoom. So the bars were drawn and inert. It
looked right in a browser, where there is no window to drag at all.
Rule: a CSS property that Wails acts on is a request, not a behaviour; check
that the script which carries the request out is loaded, and check the app's
own window, not only a browser.

## 2026-11-26: the bars in the lists began at a different place on every row
A row put a number beside a bar, and the number was as wide as its own
digits, so the bar after it moved from row to row (ea2078b). Each card now
has a number column as wide as its widest number (`--num`), the digits are
right-aligned in it, and the bar has a fixed width (f703d71).
Rule: a row with a number beside a bar fixes the number's width (`min-width`
in `ch`) and right-aligns it, or the bar becomes a second variable.

## 2026-11-26: the stats calendar spilled under the next card on a wide window
The heatmap had twelve `1fr` columns, and a `1fr` track is `minmax(auto, 1fr)`:
the days were at least as wide as their content and grew with the window, so
above about 1440px the last columns ran under Results. It had been checked at
1200, 820 and 620px, none of which shows it (ea2078b). Months, weekday marks
and days now share one grid, the columns are `minmax(0, 1fr)`, and the row's
cards carry `min-width: 0` (b729969).
Rule: check a layout at the widest window (1920px) as well as the narrow
ones; a `1fr` track is `minmax(auto, 1fr)` until you say otherwise.

## 2026-11-26: the design page still said the review queue has two answers
the phase document's "已定" list was written before `schedule.go` and kept "答对间隔 ×2，答错
回 1 天" after the code had settled on three grades (忘了 / 勉强 / 记得) with a
1.5× step for 勉强 (15e62ee).
Rule: once the code exists, a decision list is re-read against its tests; an
"已定" line with no test behind it is a guess.

## 2026-11-26: a copy of the Luogu client carried its mutex
The cookie check wanted a client of its own, so it copied the shared one, and
`go vet` refuses a struct holding a `sync.Mutex` copied by value (0d9357a). It
got its own constructor instead.
Rule: `go vet ./...` before a commit; a copied lock is a bug vet finds and a
test does not.

## 2026-11-26: the difficulty scale was seven levels, and Luogu has eight
The P1 draft took "difficulty 1-7" from the problem pages' JSON; the site's
`/_lfe/config` lists 0-8 (入门 … NOI/NOI+/CTS), which a real account confirmed
only after the seven-level schema had shipped (fcb919e). The unified scale then
needed migration 002 to rebuild `problem`, because SQLite can't change a
`CHECK` (9b80fa5).
Rule: a range that goes into a `CHECK` is read from the source's own enum
(`/_lfe/config`, a `<select>`, its docs), not from the values one page
happened to show.

## 2026-11-26: rebuilding a table in a migration would have cascaded its rows away
Migration 002 drops and recreates `problem`, whose `id` `submission` and
`review` point at with `ON DELETE CASCADE`; with `foreign_keys=ON` the drop
would have emptied the children. `PRAGMA foreign_keys` is a no-op inside a
transaction, and `database/sql` may run each statement on a different pooled
connection, so the setting is not one a loop of transactions inherits
(9b80fa5). Migrations now run on one dedicated `*sql.Conn` with foreign keys
off, and each checks `PRAGMA foreign_key_check` before it commits.
Rule: run migrations on one connection with foreign keys off and check the
links before the commit; never flip a PRAGMA inside a transaction or trust
the pool to keep it.

## 2026-11-26: the detail page's "Open on Luogu" did nothing in the Mac app
The link was `<a target="_blank">`. A WKWebView has no window to open one in:
Wails implements `runOpenPanel` and the camera prompt but not
`createWebViewWithConfiguration`, so the click was cancelled silently. The
same link in a browser worked, which is why it shipped.
Rule: a link to another site goes through `App.link()`, which asks Go
(`POST /api/open-url`) in the window. Check a page's links in the app's own
window, not only in a browser.

## 2026-11-25: the Mac app showed the prohibited icon
The bundle was created on Windows, so `CFBundleExecutable` stayed `algox.exe` while `Contents/MacOS` held `algox`. macOS treats that as a broken app and draws the circle-slash, ignoring `icons.icns`.
Rule: after the first `wails3 task common:update:build-assets`, `CFBundleExecutable` must equal `APP_NAME` with no `.exe`.

## 2026-11-25: a double-click on the window top did not zoom
`InvisibleTitleBarHeight` made the top strip start a native drag on the first
click, so the second click never reached Wails' zoom. The logo sat 84px from
the left, inside the traffic lights on a Mac with the larger title-bar buttons.
Rule: the page's header is the drag region (`--wails-draggable`); do not add
a native invisible title-bar strip beside it. Keep the brand at the same inset
as magpie (96px, level with the lights).
