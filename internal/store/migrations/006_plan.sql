-- A problem can be planned before it is attempted: "I mean to do this one"
-- is a state of the problem, not a submission (docs/product/p0.md, 计划).
-- planned_at is when it was added, NULL for every problem that is not in the
-- plan; the first submission clears it, so nothing has to be maintained.

ALTER TABLE problem ADD COLUMN planned_at INTEGER;
