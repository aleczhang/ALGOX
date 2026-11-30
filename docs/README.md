# Documentation

Four kinds of document, each answering a different question. Pick the one that
owns the question, and keep the fact there alone.

| Kind | Question it answers | Where |
| --- | --- | --- |
| **Product design** | What does ALGOX decide, and why? Which states exist, what enters a list, what a page shows? | [`product/`](product/), by phase: [P0](product/p0.md) (history, notes), [P1](product/p1.md) (queue, stats) |
| **Subsystem reference** | How does the code keep that decision: responsibilities, runtime paths, contracts, failure behavior? | [`subsystems/`](subsystems/) — [GUI app shell](subsystems/gui-shell.md), [Store](subsystems/store.md) |
| **Code standards** | How is code written and checked here? | [`code-standards.md`](code-standards.md) |
| **Lessons** | What did earlier work get wrong, and what rule would have caught it? | [`../LESSONS.md`](../LESSONS.md) |
| **Ideas** | What is not decided yet: one row per idea, with why it is worth doing and what is already known about it | [`product/backlog.md`](product/backlog.md) |

`README.md` at the root is the front door for a person who just arrived
(what ALGOX is, how to run it); `AGENTS.md` is for a coding agent (layout,
commands, what a change has to carry). Neither holds design detail.

## Where each behaviour is described

Find the behaviour, read its design, then follow the reference for the code. An
idea that is not decided yet lives in [the backlog](product/backlog.md); once
decided it is written into the design that owns the behaviour, and a new kind of
behaviour gets its own page under `product/`.

| Behaviour | Design | Code |
| --- | --- | --- |
| Accounts and syncing (Codeforces, AtCoder, 洛谷), imports | [P0 数据来源](product/p0.md#数据来源), [P1 洛谷同步](product/p1.md#洛谷同步) | [`internal/source/`](../internal/source), [`gui/sync.go`](../internal/gui/sync.go) |
| Problem list, its filters, a problem's page | [P0 页面结构](product/p0.md#页面结构) | [GUI app shell](subsystems/gui-shell.md), [`pages/problems.js`](../internal/gui/assets/pages/problems.js) |
| The eight difficulty levels, and the CF/AtCoder bands | [P0 统一难度档位](product/p0.md#统一难度档位) | `Level()` in [`source/codeforces`](../internal/source/codeforces), [`source/atcoder`](../internal/source/atcoder), [tools/levelcal](../tools/levelcal/README.md) |
| A level's colour and label | [P0 统一难度档位](product/p0.md#统一难度档位) | `ui.pill`, `--lv0`–`--lv8` in [`assets/app.css`](../internal/gui/assets/app.css) |
| 复盘: status, causes, notes, and 待复盘 | [P0 复盘状态](product/p0.md#复盘状态) | [Store: Status](subsystems/store.md), [`store/read.go`](../internal/store/read.go) |
| 复习: what enters the queue, the intervals | [P1 复习队列](product/p1.md#复习队列与间隔重复已完成) | [Store: Review queue](subsystems/store.md), [`store/schedule.go`](../internal/store/schedule.go), [`store/review.go`](../internal/store/review.go) |
| Leaving the review work: 不复习, the difficulty floor | [P0 不复习](product/p0.md#不复习单题), [P1 复习队列](product/p1.md#复习队列与间隔重复已完成) | [Store: Skipped problems](subsystems/store.md), [`store/skip.go`](../internal/store/skip.go) |
| 计划: problems not attempted yet, their catalogue | [P0 计划](product/p0.md#计划) | [Store: Plan](subsystems/store.md), [`store/plan.go`](../internal/store/plan.go), [`internal/catalog`](../internal/catalog) |
| Stats: calendar, platforms, levels, verdicts, causes | [P1 统计看板](product/p1.md#统计看板与热力图已完成) | [`store/stats.go`](../internal/store/stats.go), [`pages/stats.js`](../internal/gui/assets/pages/stats.js) |
| The window, the page, the JSON API, Browser access, `algox web` | [P0 页面结构](product/p0.md#页面结构) | [GUI app shell](subsystems/gui-shell.md) |
| `algox.db`: tables, migrations, imports, writes | [P0 数据结构](product/p0.md#数据结构sqlite) | [Store](subsystems/store.md) |
| Settings, the data folder's files | [GUI app shell](subsystems/gui-shell.md) | [`internal/settings`](../internal/settings), [`internal/appdir`](../internal/appdir) |

## Keeping it true

- **One fact, one place.** Product rules go in `product/`; code contracts go in
  `subsystems/`; mistakes go in `LESSONS.md`. Link to the other page rather than
  repeating it — two copies drift, and the one nobody updated wins by accident.
- **A change to a documented behaviour updates its design in the same commit**,
  and a change to an interface, runtime path or failure mode updates its
  reference. The rules are in [AGENTS.md](../AGENTS.md) and
  [code-standards.md](code-standards.md#docs).
- **A subsystem page names the tests that prove it**, and the commit that writes
  it checks that each name exists.
- **Product designs are written in Chinese**, the rest of the documentation in
  English: the product docs are the student's record, the rest is the code's.
- **Facts about another site or file are checked against the real thing** before
  they are written down — an endpoint, a field name, a page size. Where the
  source lists its own values, the page uses that list, not one sample.
