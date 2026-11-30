# Documentation

Four kinds of document, each answering a different question. Pick the one that
owns the question, and keep the fact there alone.

| Kind | Question it answers | Where |
| --- | --- | --- |
| **Product design** | What does ALGOX decide, and why? Which states exist, what enters a list, what a page shows? | [`product/`](product/), by subject: [model](product/model.md) (a problem: tables, states, levels), [pages](product/pages.md) (what a student sees), [sources](product/sources.md) (where the data comes from), [practice](product/practice.md) (what to do next), plus [history](product/history.md) |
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
| Accounts and syncing (Codeforces, AtCoder, 洛谷), imports | [sources: 三家平台](product/sources.md#三家平台), [洛谷](product/sources.md#洛谷) | [`internal/source/`](../internal/source), [`gui/sync.go`](../internal/gui/sync.go) |
| The catalogue cache (titles, difficulties, contests) | [sources: 题库副本](product/sources.md#题库副本) | [`internal/catalog`](../internal/catalog) |
| Problem list, its filters, a problem's page | [pages: 题目](product/pages.md#题目) | [GUI app shell](subsystems/gui-shell.md), [`pages/problems.js`](../internal/gui/assets/pages/problems.js) |
| The window, Settings, Browser access, `algox web` | [pages](product/pages.md), [设置](product/pages.md#设置) | [GUI app shell](subsystems/gui-shell.md), [`internal/settings`](../internal/settings) |
| The eight difficulty levels, and the CF/AtCoder bands | [model: 统一难度档位](product/model.md#统一难度档位) | `Level()` in [`source/codeforces`](../internal/source/codeforces), [`source/atcoder`](../internal/source/atcoder), [tools/levelcal](../tools/levelcal/README.md) |
| A level's colour and label | [model: 统一难度档位](product/model.md#统一难度档位) | `ui.pill`, `--lv0`–`--lv8` in [`assets/app.css`](../internal/gui/assets/app.css) |
| 复盘: status, causes, notes, and 待复盘 | [model: 复盘状态](product/model.md#复盘状态) | [Store: Status](subsystems/store.md), [`store/read.go`](../internal/store/read.go) |
| 复习: what enters the queue, the intervals | [practice: 复习队列](product/practice.md#复习队列与间隔重复) | [Store: Review queue](subsystems/store.md), [`store/schedule.go`](../internal/store/schedule.go), [`store/review.go`](../internal/store/review.go) |
| Leaving the review work: 不复习, the difficulty floor | [model: 不复习](product/model.md#不复习单题), [practice: 复习队列](product/practice.md#复习队列与间隔重复) | [Store: Skipped problems](subsystems/store.md), [`store/skip.go`](../internal/store/skip.go) |
| 计划: problems not attempted yet, and their metadata | [practice: 计划](product/practice.md#计划), [model: 计划是题目的一个状态](product/model.md#计划是题目的一个状态) | [Store: Plan](subsystems/store.md), [`store/plan.go`](../internal/store/plan.go) |
| Stats: calendar, platforms, levels, verdicts, causes | [practice: 统计看板](product/practice.md#统计看板与热力图) | [`store/stats.go`](../internal/store/stats.go), [`pages/stats.js`](../internal/gui/assets/pages/stats.js) |
| `algox.db`: tables, migrations, imports, writes | [model: 数据结构](product/model.md#数据结构sqlite) | [Store](subsystems/store.md) |
| Why the first two batches were chosen | [history](product/history.md) | `git log` |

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
