-- The P0 tables of docs/product/p0.md. Times are Unix seconds, UTC.

-- Built-in platforms (codeforces, atcoder, luogu) and the user's own.
CREATE TABLE platform (
  id        TEXT PRIMARY KEY,
  name      TEXT NOT NULL,
  builtin   INTEGER NOT NULL DEFAULT 0 CHECK (builtin IN (0, 1)),
  engine    TEXT,
  base_url  TEXT
);

CREATE TABLE account (
  id          INTEGER PRIMARY KEY,
  platform_id TEXT NOT NULL REFERENCES platform(id),
  handle      TEXT NOT NULL,
  cursor      TEXT,
  synced_at   INTEGER,
  UNIQUE (platform_id, handle)
);

CREATE TABLE contest (
  id          INTEGER PRIMARY KEY,
  platform_id TEXT NOT NULL REFERENCES platform(id),
  remote_id   TEXT NOT NULL,
  title       TEXT NOT NULL,
  start_at    INTEGER,
  duration_s  INTEGER,
  UNIQUE (platform_id, remote_id)
);

CREATE TABLE problem (
  id          INTEGER PRIMARY KEY,
  platform_id TEXT NOT NULL REFERENCES platform(id),
  pid         TEXT NOT NULL,
  contest_id  INTEGER REFERENCES contest(id),
  title       TEXT NOT NULL,
  url         TEXT,
  diff_raw    TEXT,
  diff_level  INTEGER NOT NULL DEFAULT 0 CHECK (diff_level BETWEEN 0 AND 7),
  UNIQUE (platform_id, pid)
);
CREATE INDEX problem_platform ON problem(platform_id);

CREATE TABLE tag (
  id    INTEGER PRIMARY KEY,
  name  TEXT NOT NULL UNIQUE
);
CREATE TABLE problem_tag (
  problem_id INTEGER NOT NULL REFERENCES problem(id) ON DELETE CASCADE,
  tag_id     INTEGER NOT NULL REFERENCES tag(id),
  PRIMARY KEY (problem_id, tag_id)
);

CREATE TABLE import_run (
  id          INTEGER PRIMARY KEY,
  account_id  INTEGER REFERENCES account(id),
  platform_id TEXT NOT NULL REFERENCES platform(id),
  kind        TEXT NOT NULL CHECK (kind IN ('sync', 'paste', 'manual')),
  started_at  INTEGER NOT NULL,
  finished_at INTEGER,
  result      TEXT NOT NULL CHECK (result IN ('ok', 'failed', 'running')),
  fetched     INTEGER NOT NULL DEFAULT 0,
  added       INTEGER NOT NULL DEFAULT 0,
  error       TEXT
);

-- Platform facts; only an import writes them.
CREATE TABLE submission (
  id           INTEGER PRIMARY KEY,
  platform_id  TEXT NOT NULL REFERENCES platform(id),
  remote_id    TEXT,
  account_id   INTEGER REFERENCES account(id),
  problem_id   INTEGER NOT NULL REFERENCES problem(id) ON DELETE CASCADE,
  submitted_at INTEGER NOT NULL,
  verdict      TEXT NOT NULL CHECK (verdict IN ('AC', 'WA', 'TLE', 'MLE', 'RE', 'CE', 'OTHER')),
  verdict_raw  TEXT,
  score        REAL,
  language     TEXT,
  time_ms      INTEGER,
  memory_kb    INTEGER,
  in_contest   INTEGER CHECK (in_contest IN (0, 1)),
  code         TEXT,
  source       TEXT NOT NULL CHECK (source IN ('api', 'paste', 'manual')),
  import_id    INTEGER REFERENCES import_run(id),
  UNIQUE (platform_id, remote_id)
);
CREATE INDEX submission_problem ON submission(problem_id, submitted_at);
CREATE INDEX submission_account ON submission(account_id);
-- A pasted or hand-entered submission has no remote id; the same one
-- pasted twice is caught by its problem, time and verdict.
CREATE UNIQUE INDEX submission_noid ON submission(problem_id, submitted_at, verdict)
  WHERE remote_id IS NULL;

-- The student's own judgement, one per problem; an import never writes it.
CREATE TABLE review (
  problem_id     INTEGER PRIMARY KEY REFERENCES problem(id) ON DELETE CASCADE,
  status         TEXT CHECK (status IN ('ac', 'ac_editorial', 'partial', 'failed')),
  used_editorial INTEGER NOT NULL DEFAULT 0 CHECK (used_editorial IN (0, 1)),
  minutes        INTEGER,
  notes          TEXT,
  code           TEXT,
  updated_at     INTEGER NOT NULL
);
CREATE TABLE review_cause (
  problem_id INTEGER NOT NULL REFERENCES review(problem_id) ON DELETE CASCADE,
  cause      TEXT NOT NULL CHECK (cause IN ('misread', 'wrong_idea', 'edge_case', 'overflow',
                                            'complexity', 'impl_bug', 'template', 'unknown_algo')),
  PRIMARY KEY (problem_id, cause)
);
