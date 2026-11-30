-- AtCoder Problems' problems.json gives each entry a title that begins with the
-- index of the contest the entry is for, and a problem reused by a practice
-- contest is listed under that contest: abc301_e is "H. Pac-Takahashi" there,
-- not "Pac-Takahashi". The sync stored that title as it was, and the file's own
-- `name` field — the problem's title without an index — is what the sync reads
-- now (atcoder.problemTitle).
--
-- This clears the shipped titles that are still carrying one. It is the same
-- rule as atcoder.PlainTitle: a "<index>. " prefix, where the index is 1 to 5
-- letters or digits ("A", "Ex", "A2"), and something left after it.

WITH fix AS (
  SELECT id,
         trim(substr(title, instr(title, '. ') + 2)) AS plain,
         substr(title, 1, instr(title, '. ') - 1) AS idx
  FROM problem
  WHERE platform_id = 'atcoder' AND instr(title, '. ') BETWEEN 2 AND 6
)
UPDATE problem
SET title = (SELECT plain FROM fix WHERE fix.id = problem.id)
WHERE id IN (SELECT id FROM fix WHERE idx NOT GLOB '*[^0-9A-Za-z]*' AND plain <> '');
