# 数据来源：题和提交从哪里来

状态：已实现。三家的接口、增量同步的位置、限速与失败处理，以及它们各自的事实
（洛谷的 cookie、AtCoder 的标题字段）。这些数据怎么存见 [model](model.md)。

## 三家平台

| 平台 | 接口 | 增量同步 | 拿不到 |
| --- | --- | --- | --- |
| Codeforces | 官方 `user.status?handle=&from=&count=1000`，每 2 秒最多 1 次；比赛名取 `contest.list`，只在有未知比赛时调用 | `cursor` 为已见最大提交 id。从最新往旧翻，越过 `cursor` 后再多翻到“该账号已有最新提交时间前 3 天”为止；这段内结果变了的提交（系统测试、被 hack、`SKIPPED`）就更新 | 源代码、Gym |
| AtCoder | 官方无提交 API。取 AtCoder Problems（非官方）`v3/user/submissions?user=&from_second=`，每次 500 条、按时间升序，间隔 ≥ 1 秒；标题/难度/比赛取自 `internal/catalog` 那份题库副本（与〔题库副本〕一节同一份，7 天），副本里没有这条题/这场比赛时才重新下载三个文件 | `cursor` 为最新 `epoch_second`；从“已有最新提交前 3 天”起再读一遍，结果变了的更新 | 源代码、标签；数据比官网晚，接口可能失效 |
| 洛谷 | 无公开 API；读页面自己的 JSON（`x-lentille-request: content-only` + `x-requested-with: XMLHttpRequest`），`/record/list?user=&page=` 用账号 cookie（`_uid`、`__client_id`）；标签取题目页与 `_lfe/tags`，枚举取 `/_lfe/config`，每次间隔 ≥ 1 秒 | `cursor` 为最新记录号；从已有最新提交时间起往前翻到整页都更旧。**何时停页看响应自己的 `perPage` 与已收条数**（不是代码里假设的 20）：短页、收满 `count`、整页更旧，三者任一即停 | 源代码；未评测完的记录 |
| 机构 OJ | 归档，不做了（见 [阶段记录](history.md#两批共有的不做)）；粘贴导入的入口已删除，旧数据仍留在库里 | — | — |

`cursor` 只前进：新一次同步算出的位置比存着的更旧时（更窄的重读、最新提交被删），保留原值，
否则下一次会把整段历史再读一遍。三家的 `cursor` 都是十进制数字（提交 id、秒、记录号）。
AtCoder 的题目**标题取 `name`，不取 `title`**：`problems.json` 把一道题挂在“用到它的比赛”下
（练习赛 ADT 会再收一次），`title` 因此带着那个比赛的题号——abc301_e 在 ADT 里是
`H. Pac-Takahashi`。`name` 才是题目自己的名字（前后空格要去掉）。

Codeforces 同步的细节：
- 只同步该账号交过的题：题目信息取自它的提交，不拉全站题库。
- 评测中（`TESTING`、无结果）的提交跳过，下次再取。
- Gym（比赛号 ≥ 100000）跳过。
- 保存用户名时用 `user.info` 验证，并改为 CF 返回的标准大小写。
- 限流（`Call limit exceeded`）时等 5 秒重试一次，仍失败则本次同步失败。
- 赛时：`participantType` 为 `CONTESTANT`、`OUT_OF_COMPETITION` 算赛时，`PRACTICE`、`VIRTUAL` 算赛后。

AtCoder 同步的细节：
- 只同步该账号交过的题（AtCoder 没有练习区，赛后在比赛页面交题就是训练）。
- 没有官方提交接口，用社区项目 AtCoder Problems；它要求调用间隔 ≥ 1 秒，数据比官网晚。
- 保存用户名时请求 `atcoder.jp/users/<handle>`，404 为不存在；用户名不区分大小写，按输入保存。
- 赛时：提交时间落在比赛的开始与时长之间即为赛时；比赛未知则留空。
- 题目难度用 AtCoder Problems 的估算值，按上表换算档位；没有估算的档位为 0。
- 被限流（429/503）时等 5 秒重试一次，仍失败则本次同步失败。

## 洛谷

### 已经验证的事实（2026-11-26，用真实账号 1382799 实测）

洛谷没有公开 API；下面都是页面自己的 JSON 接口。

| 事项 | 结果 |
| --- | --- |
| 认证 | 只需 cookie 里的 `_uid` 和 `__client_id`；`C3VK` 不必带 |
| 请求头 | 浏览器 UA + `x-lentille-request: content-only` + `x-requested-with: XMLHttpRequest`；不需要 csrf token、referer |
| 提交记录 | `GET /record/list?user=<uid>&page=N`，JSON，每页 20 条，`count` 给总数；`status`、`score`、`time`、`memory`、`submitTime`、`language`、`contest`、`problem`（pid、name、difficulty）都在 |
| 枚举含义 | `GET /_lfe/config` 给出权威表：`RecordStatus`、`CodeLanguage`、`ProblemDifficulty`、`ProblemType` |
| 题目标签 | `GET /problem/<pid>`（同上请求头）返回 `tags` 数字 id；`GET /_lfe/tags` 给出 id → 名称 |
| 做题概况 | `GET /user/<uid>/practice` 返回 `passed`、`submitted` 两份题单和用户资料（名字、通过题数）；用来校验 uid |
| 未登录 | `record/list` 返回 401；`problem/<pid>` 与 `_lfe/tags` 不需要登录 |

**状态码**（`RecordStatus`）：12 Accepted、2 Compile Error、11 Unknown Error、14 Unaccepted、0/1 未评测完、
21–23 与 hack 有关。

**难度**（`ProblemDifficulty`）：0 暂无评定，1 入门、2 普及−、3 普及、4 普及+/提高−、5 提高、
6 提高+/省选−、7 省选/NOI−、8 NOI/NOI+/CTS。

### 设计

- **账号**：`handle` 存洛谷 UID；保存时用 `/user/<uid>/practice` 校验并取显示名。
- **凭据**：cookie 存 `$ALGOX_HOME/luogu-cookie.json`（0600），只留 `_uid`、`__client_id`；页面提供
  “粘贴 cookie”与“清除”，不进数据库、不进 `settings.json`。
- **同步**：
  1. `BeginImport`，记录进行中。
  2. 逐页翻 `/record/list?user=<uid>&page=N`，按提交号去重，`cursor` 存最新提交号；停页的条件见
     上面〔三家平台〕洛谷那一行（按响应自己的 `perPage` 与 `count`，不假设页大小）。
  3. 未评测完（状态 0/1）跳过，下次再取。
  4. 新题号取标签：每题一次 `/problem/<pid>`，标签 id 经 `_lfe/tags` 换成名称。
  5. `contest` 非空时写入比赛（名称、开始、结束 = 开始 + 时长），并据此定 `in_contest`。
  6. 转成 `store.Batch`：`remote_id` 为提交号，`score` 存得分，语言名由 `_lfe/config` 的
     `CodeLanguage` 转出，`source` 为 `api`。
  7. `FinishImport`。
- **限速**：两次请求至少 1 秒；302 循环或 429 时等 5 秒重试一次，仍失败则整次同步失败。
- **失败要说清**：cookie 失效（401）时导入记录写“洛谷 cookie 失效，请在导入页重新粘贴”，不动 cursor。
- **量级**：331 条记录、90 道题的账号约 17 次记录请求 + 90 次标签请求 ≈ 2 分钟；之后的增量同步只
  翻新记录。

### 已定并已实现

- 难度 8 档，与洛谷一一对应（`002_levels.sql` 迁移，CF/AtCoder 按新表换算）。
- 洛谷 `14 Unaccepted` 用粗的 `WA`，不逐条取记录详情；`score` > 0 时即为“部分分”。
- `diff_raw` 对洛谷留空：`diff_level` 已是洛谷自己的档位，不重复存。
- 题目页取不到（私题、团队题会回 403）时，用记录里的题名和难度，只是没有标签。
- 实测（账号 1382799）：首次同步 331 条记录、142 道题，约 3.5 分钟；再同步 5 秒、新增 0 条。
  慢在每道新题一次标签请求（1 秒间隔）；以后可以改用题目列表页批量取。

### 结果归一

| 洛谷 `status` | ALGOX `verdict` |
| --- | --- |
| 12 Accepted | `AC` |
| 2 Compile Error | `CE` |
| 14 Unaccepted，`score` 为 0 | `WA`（粗） |
| 14 Unaccepted，`score` > 0 | `WA`，`score` 为得分（→ 状态“部分分”） |
| 11 Unknown Error、21–23 | `OTHER` |

洛谷的 `14 Unaccepted` 不说明是 WA、TLE、RE 还是 MLE，真正的失败类型在记录详情页
（`/record/<id>` 的 `detail`）。要精确就得每条失败记录再请求一次。

## 题库副本

AtCoder 与 CF 各有一份全站题库（`problem-models.json` + `problems.json`、`problemset.problems`），
下载一次存在数据目录的 `catalog-<平台>.json`，七天内复用，抓不到时用旧的。计划的查题与补全标题、
以及 AtCoder 同步遇到新题时，都读这一份副本；洛谷没有这种列表，只能按题抓页面（1 秒一题）。

标题取哪个字段、以及为什么不能取另一个，见上面〔三家平台〕里 AtCoder 那一段。
