-- AtCoder's bands were refitted in 004; Codeforces' are refitted the same
-- way and against the same yardstick (docs/product/p0.md, 统一难度档位):
-- 10701 problems that Luogu mirrors from Codeforces and already rates. The
-- old bands were a guess and agreed with Luogu's label 29% of the time;
-- these agree 65%.
--
-- Codeforces' ratings come in steps of 100, so each edge sits between two:
-- < 900 is 入门, i.e. 800 and below. A raw that is not a positive number
-- (a Gym problem, say) keeps the level it had.

UPDATE problem
SET diff_level = CASE
  WHEN CAST(diff_raw AS REAL) < 900  THEN 1
  WHEN CAST(diff_raw AS REAL) < 1200 THEN 2
  WHEN CAST(diff_raw AS REAL) < 1700 THEN 3
  WHEN CAST(diff_raw AS REAL) < 2100 THEN 4
  WHEN CAST(diff_raw AS REAL) < 2400 THEN 5
  WHEN CAST(diff_raw AS REAL) < 2600 THEN 6
  WHEN CAST(diff_raw AS REAL) < 3100 THEN 7
  ELSE 8 END
WHERE platform_id = 'codeforces'
  AND diff_raw IS NOT NULL
  AND (diff_raw GLOB '-[0-9]*' OR diff_raw GLOB '[0-9]*')
  AND CAST(diff_raw AS REAL) > 0;
