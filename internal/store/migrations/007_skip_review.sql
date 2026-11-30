-- Any single problem can be taken out of the review work by hand: a missed
-- 入门 problem that was worth nothing, a synced problem the student doesn't
-- want to see again. It is a state of the problem, not of a review (many
-- problems have no review row at all), and nothing else ever writes it:
-- a sync keeps it, so it stands until the student undoes it.
--
-- skip_review = 1 keeps the problem out of 待复盘 (docs/product/p0.md) and out
-- of the review queue; NULL/0 is every other problem.

ALTER TABLE problem ADD COLUMN skip_review INTEGER;
