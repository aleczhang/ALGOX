# Store

`internal/store` owns `algox.db`, the SQLite database of platforms,
accounts, problems, submissions, reviews and imports. Nothing else opens the
file. The product rules it follows (what each table means, how a status is
worked out) are in [模型](../product/model.md#数据结构sqlite); this page covers
how the package keeps them.

## Responsibilities and sources of truth

| Part | Responsibility | Source |
| --- | --- | --- |
| Schema | The tables, indexes and `CHECK`s. The SQL file is the source of truth; model.md only sketches it. | [`migrations/001_init.sql`](../../internal/store/migrations/001_init.sql) |
| Opening | `Open(path)` uses `modernc.org/sqlite` (pure Go, no CGO). Every pooled connection sets `foreign_keys=ON`, `journal_mode=WAL` and `busy_timeout=5000`, so cascades work and the window and a browser can write at once. | [`store.go`](../../internal/store/store.go) `Open` |
| Migrations | `migrations/NNN_*.sql`, run in order up to `PRAGMA user_version`; each runs with its version bump in one transaction. The run holds one `*sql.Conn` with `foreign_keys=OFF`, because a migration that rebuilds a table drops it and the children would cascade away (`PRAGMA foreign_keys` is a no-op inside a transaction, and the pool hands out other connections); each migration runs `PRAGMA foreign_key_check` and refuses to commit a dangling row. Before changing an existing database it is copied to `algox.db.bak-<old version>` (0600) after a WAL checkpoint. A database newer than the binary is refused. | `migrate`, `apply`, `backup` |
| Start-up | Each open adds the built-in platforms (`INSERT OR IGNORE`) and marks imports left `running` as `failed`. | `start` |
| Reads | `Platforms`, `Problems(Filter)`, `Problem(id)`, `ProblemID`, `Overview(now)`, `Accounts`, `Imports`, `ParseLink(url)`. JSON names follow the pages' `store.js`. `ParseLink` reads a pasted problem address into its platform and problem id, one of the three platforms' own shapes by regexp; no match is `nil`, not an error. | [`read.go`](../../internal/store/read.go), [`link.go`](../../internal/store/link.go) |
| Status | A problem's review status and whether it waits for a review are worked out by `statusOf`, never stored: planned (in the plan, no submission), else the student's own status, else AC (with or without the editorial), else partial (a score above 0), else failed. It waits when nothing explains it yet — the status isn't `ac`, or the pass was a struggle — and it has no cause; `struggled` is three or more rejected submissions before the first AC (`StruggleAttempts`, counted by `rowsSQL`) or the editorial read. The store's review floor takes the easy ones back out (`inReviewFloor`), so `Row.Pending` is `statusOf` less the floor, and `Row.FailedBeforeAC` carries the count the page explains with. `Filter.Status` takes one of them, or one of the two derived states the list's column prints — `FilterPending` (待复盘) and `FilterSkipped` (已跳过) — so one control can ask for any of the eight; status filters therefore run in Go after the query. | `statusOf`, `waitsForReview`, `inReviewFloor`, `queryRows` |
| Plan | `problem.planned_at` is when the problem was put in the plan, `NULL` for everything else. `SetPlan(platform, items, now)` upserts problems without a submission and sets the mark (adding twice answers `already`, changing nothing); `RemovePlan(id)` clears it, and deletes the row when nothing else points at it (no submission, no review). A planned problem is out of the review queue (`SyncTasks`), out of `Overview`'s total and out of `Stats`. The first submission written clears the mark, so the plan graduates into whatever that submission says. `PlanGaps` answers the planned problems with no title of their own; `RefreshProblem(id, in)` writes what a catalogue now says — the catalogue wins where it has something to say, and submissions, the review and the mark are untouched. | [`plan.go`](../../internal/store/plan.go), [`migrations/006_plan.sql`](../../internal/store/migrations/006_plan.sql) |
| Writes by the student | `SaveReview` writes `review` and replaces `review_cause` in one transaction. Nothing else writes those two tables. | [`write.go`](../../internal/store/write.go) |
| Statistics | `Stats(now)` answers the twelve-week calendar (each day's local start, days after today marked), problems and accepted ones by platform and by level 1–8, submissions by verdict and reviews by cause, ordered as the schema lists them. No table of its own. | [`stats.go`](../../internal/store/stats.go) |
| AtCoder titles | A problem's title is the catalogue's `name`, never its `title`: `problems.json` files a problem under the contest its entry is for — AtCoder Daily Training re-lists abc301_e as its H — and the `title` field carries that entry's index (`H. Pac-Takahashi`). `atcoder.PlainTitle` is the one rule for taking such a prefix off; migration 008 applied it to the titles earlier syncs stored, and `catalog` applies it to a kept copy so a refresh cannot write one back. | [`atcoder.go`](../../internal/source/atcoder/atcoder.go), [`catalog.go`](../../internal/catalog/catalog.go), [`migrations/008_atcoder_titles.sql`](../../internal/store/migrations/008_atcoder_titles.sql) |
| Skipped problems | `problem.skip_review` is the student's "not this one": `SetSkip(id, skip, now)` writes it and runs `SyncTasks`, so the problem leaves the queue (its `review_task` row goes, its `review_log` answers stay) and stops being 待复盘 (`statusOf` reports `pending` false, `Row.Pending` with it). Nothing else writes the column — an import or a sync never clears it. `Filter.Skipped` selects only these. | [`skip.go`](../../internal/store/skip.go), [`migrations/007_skip_review.sql`](../../internal/store/migrations/007_skip_review.sql) |
| Review queue | `review_task` holds one task a problem (due date, interval, answers), `review_log` every answer. `SyncTasks` adds a problem that belongs in the queue — accepted (`ac` or `ac_editorial`) **and** explained by a cause, since the cause is the ticket — due tomorrow, and drops one that no longer does; it runs on open, on a review save and after an import. A problem that was never accepted is out, so a database written by the older rule (anything not `ac` was queued) empties itself at the next open; its `review_log` answers stay. `SetReviewFloor(level)` sets settings.json's `review_floor` (1 is 入门, 0 is off) and nothing else: the floor decides what is asked about, which is derived, and never takes an explained problem out of the queue. | `Due` lists today's queue, `Grade` applies `Next` and logs it; 60 days means mastered (`due_at = 0`, stays out). Due dates fall at the local start of a day. | [`schedule.go`](../../internal/store/schedule.go), [`review.go`](../../internal/store/review.go), [`migrations/003_review.sql`](../../internal/store/migrations/003_review.sql) |
| Writes by imports | `BeginImport` records a `running` run; `FinishImport(run, batch)` writes the batch and marks the run `ok` in one transaction; `FailImport` marks it `failed`. Imports never touch reviews, and a stored title is only replaced by a real one: a batch that knows a problem by nothing but its id (AtCoder's, when the sync loaded no catalogue) leaves the title alone rather than writing `abc486_a` over it. | `BeginImport`, `FinishImport`, `write`, `FailImport` |
| Platforms and accounts | `SetAccount` answers the account with that handle, adding it if new: a new handle is a new account, so old submissions keep their owner. The three platforms are seeded on open; a database written before the paste import was removed may still hold `custom-<n>` platforms, which are read and shown like the rest but can no longer be added. | `SetAccount` |

## Runtime paths

1. **Open.** `gui.OpenData` (and `seed.Seed`) call `Open` with
   `appdir.File("algox.db")`. On an error the caller keeps the message; the
   GUI still starts and shows it.
2. **Import.** The caller calls `BeginImport`, fetches or parses, then
   `FinishImport` or `FailImport`. In `FinishImport`:
   - The batch is checked first (`Batch.check`): a problem needs a pid and a
     level 0–8; a submission needs a pid, a time above 0, a known verdict and
     source. One bad row refuses the whole batch.
   - Contests and problems are upserted on `(platform_id, remote_id)` /
     `(platform_id, pid)`. An empty field never overwrites a stored one. A
     `manual` import leaves an existing problem as it was.
   - Tags are only added.
   - Submissions are `INSERT OR IGNORE`: a known `remote_id`, or for rows with
     no id the same `(problem_id, submitted_at, verdict)` (`submission_noid`),
     is skipped. `added` counts the rows written; `fetched` the rows given.
     A skipped `api` submission whose verdict, score, time or memory changed
     takes the new values (`updated_submissions`); pasted and manual ones never change.
   - A submission's platform and account come from the run, never the caller.
   - With an account, its `synced_at` and its `cursor` are set — the cursor
     only when the batch's is further along than the stored one, so a narrow
     re-read can't walk it back and make the next sync re-read the lot.
3. **Review.** `SaveReview` checks the status, causes and minutes, upserts
   `review`, replaces its causes and answers the problem.

## Failure behavior

- A batch that can't be written, by `check` or by SQLite, writes nothing, and
  its run is marked `failed` with the reason (naming the row) before the error
  is returned.
- `FinishImport` and `FailImport` refuse a run that already finished.
- A migration that fails rolls back and leaves `user_version` as it was; the
  backup from before it stays beside the file. One that leaves a row pointing
  at a row it rebuilt away fails the same way, before the commit.
- `ErrNotFound` marks a missing problem, run or account; the GUI answers 404.
  `RemovePlan` on a problem that isn't in the plan answers no error: it is
  already out.

## Constraints

- Times are Unix seconds, UTC. Methods that need "now" take it as an argument.
- Enumerations live twice: as `CHECK`s in the schema and as Go lists
  (`Verdicts`, `Statuses`, `Causes`, `Sources`, `Kinds`) that give a clear
  error first. The page keeps its own copy for labels. Change all three
  together, with a migration.
- A schema change is a new migration file, never an edit of one that shipped.

## Verification

`go test ./internal/store`: `TestOpenMakesTablesAndBuiltins`,
`TestForeignKeysAreOn`, `TestSubmissionsAreDeduplicated`,
`TestChecksRejectUnknownValues`, `TestRunningImportFailsOnOpen`,
`TestNewerSchemaIsRefused`, `TestBackupCopiesTheDatabase`, `TestStatusOf`,
`TestProblemsFilterAndOrder`, `TestProblemsRow`, `TestProblemDetail`, `TestAccountsAndImports`, `TestOverview`,
`TestOverviewShowsEightPending`, `TestSaveReview`,
`TestSetAccountNewHandleIsNewAccount`,
`TestSyncThenResyncKeepsReview`, `TestATitleIsNeverReplacedByItsProblemId`, `TestManualTwiceAddsOnce`,
`TestManualOnExistingProblemAddsSubmissionOnly`,
`TestBadBatchFailsTheRunAndWritesNothing`, `TestImportRunLifecycle`,
`TestResyncTakesNewVerdictOfSyncedOnly`, `TestNext`, `TestIntervalReachesSixtyAfterSixAnswers`,
`TestDueAtIsTheStartOfADay`, `TestQueueEntryFollowsTheReview`, `TestGradeWalksTheIntervals`,
`TestGradeLogsEveryAnswer`, `TestDueOrdersOverdueThenEasier`, `TestOpenSeedsTheQueueForStoredProblems`, `TestStats`,
`TestHeatmapStartsOnAMonday`, `TestParseLink`, `TestPlannedProblemIsNotWaitingForReview`,
`TestPlanCountsLeaveWorkNotStartedOut`, `TestPlanGraduatesAtTheFirstSubmission`,
`TestRemovePlanDeletesWhatWasOnlyPlanned`, `TestSetPlanIsIdempotent`, `TestPlanRefusesWhatItCannotDo`,
`TestPlanGapsAreTheProblemsWithoutATitle`, `TestRefreshProblemWritesWhatTheCatalogueSays`,
`TestTheReviewFloorDecidesWhatIsAskedAbout`, `TestCursorOnlyMovesForward`,
`TestAPassAfterThreeRejectionsWaitsForAReview`, `TestTheQueueDropsProblemsThatWereNeverAccepted`,
`TestSkipTakesAProblemOutOfTheReviewWork`, `TestASkippedProblemStaysSkippedThroughASync`,
`TestMigrationClearsTheIndexAtCoderTitlesCarried`.
Demo data through the same methods: `go test ./internal/seed`.
