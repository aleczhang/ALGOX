-- The review queue (docs/product/p1.md): one task a problem, with when it
-- is due again, and a log of every answer given.

CREATE TABLE review_task (
  problem_id INTEGER PRIMARY KEY REFERENCES problem(id) ON DELETE CASCADE,
  due_at     INTEGER NOT NULL,
  interval_d INTEGER NOT NULL CHECK (interval_d BETWEEN 1 AND 60),
  reps       INTEGER NOT NULL DEFAULT 0,
  lapses     INTEGER NOT NULL DEFAULT 0,
  last_at    INTEGER,
  added_at   INTEGER NOT NULL
);
CREATE INDEX review_task_due ON review_task(due_at);

-- Every answer, kept for "which problems do I keep forgetting".
CREATE TABLE review_log (
  id         INTEGER PRIMARY KEY,
  problem_id INTEGER NOT NULL REFERENCES problem(id) ON DELETE CASCADE,
  at         INTEGER NOT NULL,
  grade      TEXT NOT NULL CHECK (grade IN ('forgot', 'hard', 'remembered', 'mastered')),
  interval_d INTEGER NOT NULL
);
CREATE INDEX review_log_problem ON review_log(problem_id, at);
