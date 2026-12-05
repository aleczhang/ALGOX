# 模型：一道题是什么

状态：已实现。这一页说 ALGOX 怎么描述一道题——有哪些表、状态怎么推、难度怎么分档。
界面与交互见 [pages](pages.md)，数据从哪来见 [sources](sources.md)，怎么练见 [practice](practice.md)。

## 数据结构（SQLite）

原则：
- 提交记录（`submission`）是平台事实，只由导入写入；复盘（`review`）是学生自己的判断，只由学生写入。重新同步不会覆盖复盘。
- 去重靠唯一键：题目 `(platform_id, pid)`，提交 `(platform_id, remote_id)`。重复导入不产生重复数据。
- 时间一律存 Unix 秒（UTC）。
- 登录凭据（如洛谷 Cookie）不进数据库，单独存 0600 文件，同 `web-page.json` 的做法。
- 没有提交号的提交（手动添加的，以及旧数据库里粘贴来的）按 `(problem_id, submitted_at, verdict)` 去重，靠部分唯一索引 `submission_noid`。
- `submission.platform_id` 写入时从题目取，调用方不传。
- 枚举字段（结果、来源、复盘状态、错因、导入类型和结果、难度档位）都有 `CHECK`。
- 内置平台在每次打开数据库时补齐；上次退出时仍为 `running` 的导入，打开时改为 `failed`。
- 迁移按 `PRAGMA user_version` 逐个执行，每个一个事务；改动已有数据库前先复制为 `algox.db.bak-<旧版本>`。

以下 SQL 是概要，以 [`001_init.sql`](../../internal/store/migrations/001_init.sql) 为准。

已定的取舍：标签全局平铺，不分平台；错因固定 8 个值；复盘每题一条；删除账号和平台还没做
（见 [想法池](backlog.md)）。

演示数据：开发用 `algox seed` 写入一批示例题，只写进单独的数据目录
（如 `ALGOX_HOME=/tmp/algox-demo`），不与真实数据混放，删掉该目录即清理。

```sql
-- 平台：内置的 codeforces / atcoder / luogu；旧数据库里可能还有
-- 自定义平台（'custom-<n>'），粘贴导入删除后不再能新建
CREATE TABLE platform (
  id        TEXT PRIMARY KEY,          -- 'codeforces' 'atcoder' 'luogu' 'custom-<n>'
  name      TEXT NOT NULL,             -- 显示名
  builtin   INTEGER NOT NULL DEFAULT 0,
  engine    TEXT,                      -- 自定义平台所用的 OJ 系统：'hydro' 'hustoj' 'qduoj' ...，未知为 NULL
  base_url  TEXT                       -- 自定义平台的地址；内置平台不用
);

-- 平台账号：一个平台可有多个账号（如大号、小号）
CREATE TABLE account (
  id          INTEGER PRIMARY KEY,
  platform_id TEXT NOT NULL REFERENCES platform(id),
  handle      TEXT NOT NULL,           -- 用户名；洛谷另需 uid 时存在 handle
  cursor      TEXT,                    -- 增量同步位置：CF 为最新提交 id，AtCoder 为最新 epoch_second
  synced_at   INTEGER,
  UNIQUE (platform_id, handle)
);

CREATE TABLE contest (
  id          INTEGER PRIMARY KEY,
  platform_id TEXT NOT NULL REFERENCES platform(id),
  remote_id   TEXT NOT NULL,           -- CF '1999'，AtCoder 'abc350'
  title       TEXT NOT NULL,
  start_at    INTEGER,
  duration_s  INTEGER,                 -- 用于判断 AtCoder 提交是否赛时
  UNIQUE (platform_id, remote_id)
);

CREATE TABLE problem (
  id          INTEGER PRIMARY KEY,
  platform_id TEXT NOT NULL REFERENCES platform(id),
  pid         TEXT NOT NULL,           -- 平台内题号：'1999C' 'abc350_d' 'P3372'
  contest_id  INTEGER REFERENCES contest(id),
  title       TEXT NOT NULL,
  url         TEXT,
  diff_raw    TEXT,                    -- 平台原始难度：CF '1600'，洛谷 '普及+/提高'
  diff_level  INTEGER NOT NULL DEFAULT 0, -- 统一档位 0–8，见〔统一难度档位〕；0 为未知
  UNIQUE (platform_id, pid)
);

CREATE TABLE tag (
  id     INTEGER PRIMARY KEY,
  name   TEXT NOT NULL UNIQUE           -- 只存平台给的标签，平铺；知识点树不做（见想法池）
);
CREATE TABLE problem_tag (
  problem_id INTEGER NOT NULL REFERENCES problem(id) ON DELETE CASCADE,
  tag_id     INTEGER NOT NULL REFERENCES tag(id),
  PRIMARY KEY (problem_id, tag_id)
);

CREATE TABLE submission (
  id           INTEGER PRIMARY KEY,
  platform_id  TEXT NOT NULL REFERENCES platform(id),
  remote_id    TEXT,                   -- 平台提交号；手动录入为 NULL
  account_id   INTEGER REFERENCES account(id),
  problem_id   INTEGER NOT NULL REFERENCES problem(id) ON DELETE CASCADE,
  submitted_at INTEGER NOT NULL,
  verdict      TEXT NOT NULL,          -- 归一后的结果，见下表
  verdict_raw  TEXT,                   -- 平台原文：'WRONG_ANSWER' 'WA' 'Unaccepted'
  score        REAL,                   -- 得分题（AtCoder、洛谷、OI 赛制）才有
  language     TEXT,
  time_ms      INTEGER,
  memory_kb    INTEGER,
  in_contest   INTEGER,                -- 1 赛时，0 赛后，NULL 未知
  code         TEXT,                   -- 导入不写这一列；只有旧数据库里粘贴来的提交有
  source       TEXT NOT NULL,          -- 'api' 'manual'；'paste' 只在旧数据库里
  import_id    INTEGER REFERENCES import_run(id),
  UNIQUE (platform_id, remote_id)
);
CREATE INDEX submission_problem ON submission(problem_id, submitted_at);

-- 复盘：每道题一条，学生自己写
CREATE TABLE review (
  problem_id     INTEGER PRIMARY KEY REFERENCES problem(id) ON DELETE CASCADE,
  status         TEXT,                 -- NULL 表示按提交记录推出；否则为学生指定的状态
  used_editorial INTEGER NOT NULL DEFAULT 0,
  minutes        INTEGER,              -- 用时
  notes          TEXT,                 -- Markdown
  code           TEXT,                 -- 学生认定的“最终代码”，可与某次提交不同
  updated_at     INTEGER NOT NULL
);
CREATE TABLE review_cause (
  problem_id INTEGER NOT NULL REFERENCES review(problem_id) ON DELETE CASCADE,
  cause      TEXT NOT NULL,            -- 见错因表
  PRIMARY KEY (problem_id, cause)
);

-- 每次同步或导入一条，用于“导入记录”和排查
CREATE TABLE import_run (
  id          INTEGER PRIMARY KEY,
  account_id  INTEGER REFERENCES account(id), -- 手动添加为 NULL，旧数据里的粘贴导入也是
  platform_id TEXT NOT NULL REFERENCES platform(id),
  kind        TEXT NOT NULL,           -- 'sync' 'manual'；'paste' 只在旧数据库里
  started_at  INTEGER NOT NULL,
  finished_at INTEGER,
  result      TEXT NOT NULL,           -- 'ok' 'failed' 'running'
  fetched     INTEGER NOT NULL DEFAULT 0,
  added       INTEGER NOT NULL DEFAULT 0,
  error       TEXT
);
```

## 归一结果 `submission.verdict`

`AC` `WA` `TLE` `MLE` `RE` `CE` `OTHER`。部分分不是一种结果：结果为 `WA` 等、且 `score` 大于 0。

| 平台原文 | 归一 |
| --- | --- |
| CF `OK` / AtCoder `AC` / 洛谷 Accepted | `AC` |
| CF `WRONG_ANSWER` / `WA` | `WA` |
| CF `PARTIAL`（得分题，得分取提交的 `points`） | `WA`，`score` 为得分 |
| CF `TIME_LIMIT_EXCEEDED` / `TLE` | `TLE` |
| CF `MEMORY_LIMIT_EXCEEDED` / `MLE` | `MLE` |
| CF `RUNTIME_ERROR` / `RE` | `RE` |
| CF `COMPILATION_ERROR` / `CE` | `CE` |
| 其他（`SKIPPED` `HACKED` `IE` …） | `OTHER` |

## 复盘状态

| 值 | 含义 | 自动推出的条件 |
| --- | --- | --- |
| `ac` | 通过 | 有 `AC` 提交，且未勾选看了题解 |
| `ac_editorial` | 看题解后通过 | 有 `AC` 提交，且勾选了看了题解 |
| `partial` | 部分分 | 无 `AC`，有 `score > 0` 的提交 |
| `failed` | 未通过 | 其余 |

“待复盘”：还没有任何错因，而且**还没有解释清楚**——没通过，或者通过得并不轻松。

**一次就过**的题不算：`ac` 且 AC 之前没有失败提交，说明这题不值得记。
**挣扎过后才通过**的题算：AC 之前有 ≥3 次失败提交，或者勾了「看题解」。这个数字从提交记录里算
出来（`submission` 里第一次 AC 之前的非 AC 条数），不是自报的；题目详情页会显示「AC 前失败 N 次」，
所以一道显示「已通过」的题出现在待复盘里时，原因看得见。

难度门槛（设置 › 跳过复习）决定**要不要问你要复盘**：档位不高于门槛的题不进待复盘，除非你自己
写了错因或勾了看题解。0 档是「暂无评定」，不是简单，永不跳过。

## 不复习（单题）

任何一道题都可以由人手动移出复盘：同步来的题太多、当期不打算再看的那几道，都算。**这是一个题的
状态**，`problem.skip_review`，与复盘行无关（很多题根本没有复盘行），同步永远不写它。

- 效果：不再「待复盘」（列表、概览的计数都不算它），也不进复习队列；已有的复习任务当场删掉，
  `review_log` 里的回答留着。状态、提交、错因、笔记都照旧。
- 放置：详情页「不复习这题」/「重新加入复习」，复习卡上也有「不复习这题」（在那里最想跳过）。
- 找回：题目列表的状态筛选里选「已跳过」，只列出这些题，进详情页就能恢复。
- 放回队列时按新任务开始（明天到期），不接续被删掉的进度。

## 错因

`misread` 读错题，`wrong_idea` 思路错，`edge_case` 边界情况，`overflow` 溢出，
`complexity` 复杂度，`impl_bug` 实现错误，`template` 模板不熟，`unknown_algo` 不会这个算法。

## 统一难度档位

八档，与洛谷完全一致（洛谷自己就是这八档），所以洛谷的难度不用换算。
CF 和 AtCoder 的两列是**对着洛谷的实际标注拟合出来的**，不是估的：工具在
[`tools/levelcal/`](../../tools/levelcal/README.md)，下面只留结论。

| 档位 | 名称 | 洛谷 | Codeforces rating | AtCoder 估算难度 |
| --- | --- | --- | --- | --- |
| 1 | 入门 | 1 | ≤ 800 | < 250 |
| 2 | 普及− | 2 | 900–1100 | 250–699 |
| 3 | 普及 | 3 | 1200–1600 | 700–1299 |
| 4 | 普及+/提高− | 4 | 1700–2000 | 1300–1899 |
| 5 | 提高 | 5 | 2100–2300 | 1900–2399 |
| 6 | 提高+/省选− | 6 | 2400–2500 | 2400–2499 |
| 7 | 省选/NOI− | 7 | 2600–3000 | 2500–3099 |
| 8 | NOI/NOI+/CTS | 8 | ≥ 3100 | ≥ 3100 |

**颜色与标签**：八档直接用洛谷自己的难度色（它的调色板 token `/_lfe/config` 里就写着：
pink、orange、gold、green、cyan、blue、purple、lapis，依次对应 1 到 8 档，0 档是灰）。
档位已经统一，所以 CF、AtCoder、洛谷的同一档是同一个颜色，不需要换算。

样式与洛谷一致：**彩色实心标签，白色文字**，外面一圈略深的描边，像印上去的一小块。洛谷这套
色值本身是按它自己的字号与标签用的，白字压上去金、橙、绿、青、灰都不到 3:1（金只有 1.6:1），
所以这五个取同色相、亮度压到刚过 3:1 的值，其余四档用洛谷原值；深色主题是同一批色相提亮后的
一套（8 档在深底上是 1.1:1），文字随之改深色，与强调色同一个做法（`--accent` / `--accent-fg`）。
变量是 `app.css` 的 `--lv0`–`--lv8` 与 `--lv-fg`，两套主题各一份。

出现的地方：题目列表的难度列、题目详情与复习卡、导入与加入计划的预览、统计页「各难度通过率」
的名称；难度筛选 chips 用同色小圆点（那里已经是胶囊按钮，再叠一层实心色会和“已选中”打架）。
筛选项不写档位数字：颜色已经指明是哪一档。

0 表示未知（洛谷的 0「暂无评定」也记为 0）。迁移 `002_levels.sql` 按七档的旧表重排了
旧数据；`004_atcoder_levels.sql` 和 `005_codeforces_levels.sql` 又把这两家的行按上表
里各自那一列重算了一遍。

做法（两家同一套，脚本在 [`tools/levelcal/`](../../tools/levelcal/README.md)，重跑
`crawl.py` → `fit.py` 即可，`fit.py` 直接打印要贴进代码和迁移的 `switch` / `CASE`）：

1. **配对**：洛谷镜像了对方的题库，每题的 `difficulty` 就是洛谷自己的八档标注，题号去掉
   前缀 `AT_` / `CF` 就是对方的题号。配上对方自己的难度（AtCoder 取 AtCoder Problems 的
   `problem-models.json`，CF 取官方 `problemset.problems` 的 `rating`），得到 AtCoder
   4813 对、CF 10701 对。
2. **拟合**：七个边界单调，使 `Σ(档位 − 洛谷标注)²` 最小。等价于把档位对难度做等距回归
   （PAVA）后取每级中点；比「让完全一致的数量最多」稳（后者结果几乎相同，脚本都打印）。
   不按热度加权，因为加权后的边界几乎不变。
3. **检查**：100 次自助重采样的边界区间（只有一个边界摆到两格以外就写 WIDE），20 次
   「一半拟合、一半检验」的留出法分数。

结果（旧表是猜的，新表是上表的两个难度列）：

| | 完全一致 | 差一档 | 差两档以上 | 平均差 | 留出法 |
| --- | --- | --- | --- | --- | --- |
| AtCoder 旧表 | 37% | 25% | 37% | 1.29 档 | — |
| AtCoder 新表 | 75% | 22% | 3.0% | 0.28 档 | 74.5% |
| CF 旧表 | 29% | 38% | 33% | 1.10 档 | — |
| CF 新表 | 65% | 32% | 2.5% | 0.37 档 | 64.7% |

旧表把高段压得太狠：全站落在第 8 档的比例，AtCoder 从 37.7% 降到 10.3%，CF 从 23.1%
降到 7.2%。CF 的 rating 只有 100 的整数倍，所以那一列写成 ≤ 800 / 900–1100 这样，边界
落在两档之间。改任何一格，`Level()`、迁移、这张表三处要一起改。

第 6 档（提高+/省选−）在 AtCoder 的镜像题里只有 98 道，且与第 5、7 档大量重叠，所以
那一格很窄（2400–2499）：AtCoder 的估算值区分不出这一档，不是漏了。没有难度的题
（CF 的 Gym、AtCoder 没有估算的题）档位为 0。

## 为什么是 8 档

当初的统一档位是 7 档，而洛谷实际有 8 档：`3 普及` 与 `4 普及+/提高−`
分别是两档，`8 NOI/NOI+/CTS` 又高于第 7 档。硬塞进 7 档必然错位，所以改了。

统一档位已是 **8 档，与洛谷一一对应**，换算表只维护一份：见
本页的〔统一难度档位〕。

已做：迁移 `002_levels.sql` 重建 `problem`，旧数据按新表重排；CF/AtCoder 的 `Level` 改八段；页面档位名称加一档。
后来 CF 与 AtCoder 的分界又分别按洛谷自己的标注拟合了一次（`004_atcoder_levels.sql`、
`005_codeforces_levels.sql`，方法与数字见本页的〔统一难度档位〕）。

## 计划是题目的一个状态

已经排好要做、但一次都还没提交的题，是**题目的一个状态**，不是一次提交：`problem.planned_at`
有值且还没有提交时，状态是「计划中」；第一次提交到达时它被清空，这题就变成提交记录说了算的样子
（未通过 → 待复盘；一次就过 → 什么都不用做）。所以没有需要人维护的东西。

- 不进「待复盘」，也不进复习队列（`SyncTasks` 跳过它），统计里不算题目数、不算通过率的分母。
- 怎么加入、怎么补全标题，见 [练习：计划](practice.md#计划)。
