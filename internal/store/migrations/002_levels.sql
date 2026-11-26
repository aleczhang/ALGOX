-- The unified difficulty becomes eight levels, matching Luogu exactly
-- (docs/product/p0.md, 统一难度档位). SQLite can't change a CHECK, so the
-- table is rebuilt with the rows' levels moved to the new bands:
--   Codeforces from the rating, AtCoder from the estimate, Luogu from its
--   own label, and anything else from the old seven levels.

CREATE TABLE problem_new (
  id          INTEGER PRIMARY KEY,
  platform_id TEXT NOT NULL REFERENCES platform(id),
  pid         TEXT NOT NULL,
  contest_id  INTEGER REFERENCES contest(id),
  title       TEXT NOT NULL,
  url         TEXT,
  diff_raw    TEXT,
  diff_level  INTEGER NOT NULL DEFAULT 0 CHECK (diff_level BETWEEN 0 AND 8),
  UNIQUE (platform_id, pid)
);

INSERT INTO problem_new (id, platform_id, pid, contest_id, title, url, diff_raw, diff_level)
SELECT id, platform_id, pid, contest_id, title, url, diff_raw,
  CASE
    WHEN diff_level = 0 THEN 0
    WHEN platform_id = 'luogu' THEN CASE diff_raw
      WHEN '入门' THEN 1 WHEN '普及−' THEN 2 WHEN '普及' THEN 3 WHEN '普及/提高−' THEN 4
      WHEN '普及+/提高' THEN 5 WHEN '普及+/提高−' THEN 4 WHEN '提高' THEN 5
      WHEN '提高+/省选−' THEN 6 WHEN '省选/NOI−' THEN 7 WHEN 'NOI/NOI+/CTS' THEN 8
      ELSE diff_level END
    WHEN diff_raw IS NOT NULL AND diff_raw <> '' AND CAST(diff_raw AS REAL) IS NOT NULL
     AND platform_id = 'codeforces' THEN CASE
      WHEN CAST(diff_raw AS REAL) < 1000 THEN 1
      WHEN CAST(diff_raw AS REAL) < 1200 THEN 2
      WHEN CAST(diff_raw AS REAL) < 1400 THEN 3
      WHEN CAST(diff_raw AS REAL) < 1600 THEN 4
      WHEN CAST(diff_raw AS REAL) < 1800 THEN 5
      WHEN CAST(diff_raw AS REAL) < 2100 THEN 6
      WHEN CAST(diff_raw AS REAL) < 2500 THEN 7
      ELSE 8 END
    WHEN diff_raw IS NOT NULL AND diff_raw <> '' AND CAST(diff_raw AS REAL) IS NOT NULL
     AND platform_id = 'atcoder' THEN CASE
      WHEN CAST(diff_raw AS REAL) < 400 THEN 1
      WHEN CAST(diff_raw AS REAL) < 600 THEN 2
      WHEN CAST(diff_raw AS REAL) < 800 THEN 3
      WHEN CAST(diff_raw AS REAL) < 1000 THEN 4
      WHEN CAST(diff_raw AS REAL) < 1200 THEN 5
      WHEN CAST(diff_raw AS REAL) < 1400 THEN 6
      WHEN CAST(diff_raw AS REAL) < 1800 THEN 7
      ELSE 8 END
    ELSE CASE diff_level
      WHEN 3 THEN 3 WHEN 4 THEN 4 WHEN 5 THEN 6 WHEN 6 THEN 7 WHEN 7 THEN 8
      ELSE diff_level END
  END
FROM problem;

DROP TABLE problem;
ALTER TABLE problem_new RENAME TO problem;
CREATE INDEX problem_platform ON problem(platform_id);
