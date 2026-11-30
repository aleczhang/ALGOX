-- AtCoder's level bands are recalibrated against Luogu's own labels
-- (docs/product/p0.md, 统一难度档位: 4813 problems that Luogu mirrors from
-- AtCoder and already rates). The old bands were a guess that put every
-- estimate 600 below its Luogu level; these are fitted and agree with
-- Luogu's label 75% of the time instead of 37%.
--
-- Only AtCoder's rows move: their diff_raw holds the estimate, so the level
-- is recomputed from it. A raw that is not a number is left alone.

UPDATE problem
SET diff_level = CASE
  WHEN CAST(diff_raw AS REAL) < 250  THEN 1
  WHEN CAST(diff_raw AS REAL) < 700  THEN 2
  WHEN CAST(diff_raw AS REAL) < 1300 THEN 3
  WHEN CAST(diff_raw AS REAL) < 1900 THEN 4
  WHEN CAST(diff_raw AS REAL) < 2400 THEN 5
  WHEN CAST(diff_raw AS REAL) < 2500 THEN 6
  WHEN CAST(diff_raw AS REAL) < 3100 THEN 7
  ELSE 8 END
WHERE platform_id = 'atcoder'
  AND diff_raw IS NOT NULL
  AND (diff_raw GLOB '-[0-9]*' OR diff_raw GLOB '[0-9]*');
