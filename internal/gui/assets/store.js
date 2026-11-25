// Store is the pages' only way to the data: problems, submissions, reviews,
// accounts and imports, in the shapes of the SQLite tables in
// docs/product/p0.md. For now it answers from mock data held in memory; a
// change is lost on reload. Each method is async so the pages won't change
// when it calls /api/* instead.
(function () {
  const DAY = 86400;
  const now = Math.floor(Date.now() / 1000);
  const ago = (days, hour) => now - days * DAY + (hour || 0) * 3600;

  // The kinds the schema allows. The labels are English keys for t().
  const VERDICTS = ["AC", "WA", "TLE", "MLE", "RE", "CE", "OTHER"];
  const STATUSES = [
    ["ac", "Accepted"],
    ["ac_editorial", "Accepted after editorial"],
    ["partial", "Partial score"],
    ["failed", "Not accepted"],
  ];
  const CAUSES = [
    ["misread", "Misread the problem"],
    ["wrong_idea", "Wrong idea"],
    ["edge_case", "Edge case"],
    ["overflow", "Overflow"],
    ["complexity", "Complexity"],
    ["impl_bug", "Implementation bug"],
    ["template", "Template not fluent"],
    ["unknown_algo", "Didn't know the algorithm"],
  ];
  const LEVELS = ["Unknown", "Entry", "Junior−", "Junior/Senior−", "Junior+/Senior", "Senior+/Provincial−", "Provincial/NOI−", "NOI/NOI+/CTSC"];

  // ---- mock rows, one array per table ----
  const platform = [
    { id: "codeforces", name: "Codeforces", builtin: 1, engine: null, base_url: "https://codeforces.com" },
    { id: "atcoder", name: "AtCoder", builtin: 1, engine: null, base_url: "https://atcoder.jp" },
    { id: "luogu", name: "洛谷", builtin: 1, engine: null, base_url: "https://www.luogu.com.cn" },
    { id: "custom-1", name: "XX 培训 OJ", builtin: 0, engine: "hydro", base_url: "https://oj.example.com" },
  ];
  const account = [
    { id: 1, platform_id: "codeforces", handle: "student_cf", cursor: "301234567", synced_at: ago(0, -2) },
    { id: 2, platform_id: "atcoder", handle: "student_ac", cursor: String(ago(1)), synced_at: ago(1, -5) },
  ];
  const contest = [
    { id: 1, platform_id: "codeforces", remote_id: "1907", title: "Codeforces Round 913 (Div. 3)", start_at: ago(40), duration_s: 8100 },
    { id: 2, platform_id: "atcoder", remote_id: "abc350", title: "AtCoder Beginner Contest 350", start_at: ago(12), duration_s: 6000 },
  ];

  const tag = [];
  const problem_tag = [];
  const problem = [];
  const submission = [];
  const review = [];
  const review_cause = [];
  let nextSub = 1;

  // add puts one mock problem, its tags, submissions and review in the tables.
  function add(p, tags, subs, rv) {
    p.id = problem.length + 1;
    problem.push(p);
    for (const name of tags) {
      let tg = tag.find(x => x.name === name);
      if (!tg) { tg = { id: tag.length + 1, name }; tag.push(tg); }
      problem_tag.push({ problem_id: p.id, tag_id: tg.id });
    }
    for (const s of subs) {
      submission.push({
        id: nextSub, platform_id: p.platform_id, remote_id: s.source === "manual" ? null : String(300000000 + nextSub * 37),
        account_id: s.account || null, problem_id: p.id, submitted_at: s.at, verdict: s.v, verdict_raw: s.raw || s.v,
        score: s.score ?? null, language: s.lang || "C++17", time_ms: s.ms ?? null, memory_kb: s.kb ?? null,
        in_contest: s.contest ?? null, code: s.code || null, source: s.source || "api", import_id: s.imp || null,
      });
      nextSub++;
    }
    if (rv) {
      review.push({ problem_id: p.id, status: rv.status || null, used_editorial: rv.editorial ? 1 : 0, minutes: rv.minutes ?? null, notes: rv.notes || "", code: rv.code || "", updated_at: rv.at || now });
      for (const c of rv.causes || []) review_cause.push({ problem_id: p.id, cause: c });
    }
  }

  const cf = (pid, title, rating, level, contestId) => ({ platform_id: "codeforces", pid, contest_id: contestId || null, title, url: "https://codeforces.com/problemset/problem/" + pid.replace(/([A-Z]\d?)$/, "/$1"), diff_raw: String(rating), diff_level: level });
  const ac = (pid, title, diff, level, contestId) => ({ platform_id: "atcoder", pid, contest_id: contestId || null, title, url: "https://atcoder.jp/contests/" + pid.split("_")[0] + "/tasks/" + pid, diff_raw: diff == null ? null : String(diff), diff_level: level });
  const lg = (pid, title, diff, level) => ({ platform_id: "luogu", pid, contest_id: null, title, url: "https://www.luogu.com.cn/problem/" + pid, diff_raw: diff, diff_level: level });
  const oj = (pid, title) => ({ platform_id: "custom-1", pid, contest_id: null, title, url: "https://oj.example.com/p/" + pid, diff_raw: null, diff_level: 0 });

  add(cf("4A", "Watermelon", 800, 1), ["brute force", "math"],
    [{ at: ago(60), v: "WA", raw: "WRONG_ANSWER", ms: 15, account: 1, imp: 1 }, { at: ago(60, 1), v: "AC", raw: "OK", ms: 15, account: 1, imp: 1 }],
    { causes: ["edge_case"], minutes: 10, notes: "w = 2 时不能分成两个正偶数，要单独判掉。", code: "int w; cin >> w;\ncout << (w > 2 && w % 2 == 0 ? \"YES\" : \"NO\");" });
  add(cf("1A", "Theatre Square", 1000, 2), ["math"],
    [{ at: ago(58), v: "WA", raw: "WRONG_ANSWER", ms: 30, account: 1, imp: 1 }, { at: ago(58, 1), v: "AC", raw: "OK", ms: 30, account: 1, imp: 1 }],
    { causes: ["overflow"], minutes: 15, notes: "n、m 到 1e9，乘积超过 int，要用 long long。" });
  add(cf("1352C", "K-th Not Divisible by n", 1200, 2), ["binary search", "math"],
    [{ at: ago(35), v: "TLE", raw: "TIME_LIMIT_EXCEEDED", ms: 1000, account: 1, imp: 1 }, { at: ago(35, 1), v: "AC", raw: "OK", ms: 31, account: 1, imp: 1 }]);
  add(cf("1520D", "Same Differences", 1200, 2), ["data structures", "hashing", "math"],
    [{ at: ago(20), v: "TLE", raw: "TIME_LIMIT_EXCEEDED", ms: 2000, account: 1, imp: 1 }, { at: ago(20, 1), v: "TLE", raw: "TIME_LIMIT_EXCEEDED", ms: 2000, account: 1, imp: 1 }]);
  add(cf("1843E", "Tracking Segments", 1600, 4), ["binary search", "brute force", "data structures"],
    [{ at: ago(9), v: "WA", raw: "WRONG_ANSWER", ms: 140, account: 1, imp: 3 }, { at: ago(9, 1), v: "WA", raw: "WRONG_ANSWER", ms: 156, account: 1, imp: 3 }, { at: ago(8), v: "AC", raw: "OK", ms: 187, account: 1, imp: 3 }],
    { editorial: true, causes: ["wrong_idea"], minutes: 90, notes: "答案对“第几次修改”单调，二分修改次数，再用前缀和检查每个区间。没想到二分答案。" });
  add(cf("1907D", "Jumping Through Segments", 1400, 3, 1), ["binary search", "constructive algorithms"],
    [{ at: ago(40, 1), v: "WA", raw: "WRONG_ANSWER", ms: 62, contest: 1, account: 1, imp: 1 }]);

  add(ac("abc086_a", "Product", -1000, 1), [],
    [{ at: ago(50), v: "AC", ms: 1, account: 2, imp: 2 }]);
  add(ac("abc085_c", "Otoshidama", 568, 2), [],
    [{ at: ago(30), v: "TLE", ms: 2205, account: 2, imp: 2 }, { at: ago(30, 1), v: "AC", ms: 6, account: 2, imp: 2 }],
    { causes: ["complexity"], minutes: 25, notes: "三重循环 2000³ 超时；枚举两种钞票，第三种直接算出来。" });
  add(ac("dp_a", "Frog 1", 485, 2), ["dp"],
    [{ at: ago(14), v: "AC", ms: 12, account: 2, imp: 2 }]);
  add(ac("dp_d", "Knapsack 1", 1074, 3), ["dp"],
    [{ at: ago(13), v: "WA", ms: 25, account: 2, imp: 2 }, { at: ago(13, 1), v: "AC", ms: 28, account: 2, imp: 2 }],
    { causes: ["overflow"], minutes: 20, notes: "价值和到 1e11，dp 数组要用 long long。" });
  add(ac("abc350_d", "New Friends", 735, 2, 2), ["union find"],
    [{ at: ago(12, 1), v: "WA", score: 0, ms: 80, contest: 1, account: 2, imp: 2 }]);

  add(lg("P3372", "【模板】线段树 1", "普及+/提高", 4), ["线段树"],
    [{ at: ago(7), v: "WA", score: 70, ms: 420, source: "manual" }, { at: ago(7, 1), v: "AC", score: 100, ms: 390, source: "manual" }],
    { causes: ["template", "overflow"], minutes: 60, notes: "懒标记下传漏了左右儿子的长度；区间和要开 long long。" });
  add(lg("P1048", "[NOIP2005 普及组] 采药", "普及−", 2), ["动态规划", "背包"],
    [{ at: ago(25), v: "AC", score: 100, ms: 20, source: "manual" }]);
  add(lg("P1219", "[USACO1.5] 八皇后 Checker Challenge", "普及/提高−", 3), ["搜索", "回溯"],
    [{ at: ago(3), v: "TLE", score: 80, ms: 1000, source: "manual" }]);

  add(oj("1003", "最短路计数"), ["最短路"],
    [{ at: ago(5), v: "WA", score: 30, ms: 210, source: "paste", imp: 4 }],
    { causes: ["impl_bug"], minutes: 50, notes: "计数没有取模；dist 相等时要累加，不是覆盖。" });
  add(oj("1021", "区间 DP 入门"), ["区间 DP"],
    [{ at: ago(4), v: "WA", score: 0, ms: 15, source: "paste", imp: 4 }]);

  const import_run = [
    { id: 1, account_id: 1, platform_id: "codeforces", kind: "sync", started_at: ago(30), finished_at: ago(30) + 14, result: "ok", fetched: 312, added: 312, error: null },
    { id: 2, account_id: 2, platform_id: "atcoder", kind: "sync", started_at: ago(1, -5), finished_at: ago(1, -5) + 4, result: "ok", fetched: 168, added: 9, error: null },
    { id: 5, account_id: 1, platform_id: "codeforces", kind: "sync", started_at: ago(2), finished_at: ago(2) + 1, result: "failed", fetched: 0, added: 0, error: "Call limit exceeded" },
    { id: 3, account_id: 1, platform_id: "codeforces", kind: "sync", started_at: ago(0, -2), finished_at: ago(0, -2) + 3, result: "ok", fetched: 40, added: 3, error: null },
    { id: 4, account_id: null, platform_id: "custom-1", kind: "paste", started_at: ago(4), finished_at: ago(4), result: "ok", fetched: 2, added: 2, error: null },
  ];

  // ---- derived values, as the SQL views or Go code will compute them ----

  // statusOf is the review status: the student's own, else the one the
  // submissions give (docs/product/p0.md, 复盘状态).
  function statusOf(pid) {
    const rv = review.find(r => r.problem_id === pid);
    if (rv && rv.status) return rv.status;
    const subs = submission.filter(s => s.problem_id === pid);
    if (subs.some(s => s.verdict === "AC")) return rv && rv.used_editorial ? "ac_editorial" : "ac";
    if (subs.some(s => s.score > 0)) return "partial";
    return "failed";
  }
  const causesOf = pid => review_cause.filter(c => c.problem_id === pid).map(c => c.cause);
  const pendingOf = pid => statusOf(pid) !== "ac" && causesOf(pid).length === 0;
  const platformOf = id => platform.find(p => p.id === id);

  // row is a problem as the list shows it.
  function row(p) {
    const subs = submission.filter(s => s.problem_id === p.id);
    return {
      id: p.id, platform: platformOf(p.platform_id), pid: p.pid, title: p.title, url: p.url,
      diff_raw: p.diff_raw, diff_level: p.diff_level,
      tags: problem_tag.filter(x => x.problem_id === p.id).map(x => tag.find(t => t.id === x.tag_id).name),
      status: statusOf(p.id), causes: causesOf(p.id), pending: pendingOf(p.id),
      reviewed: review.some(r => r.problem_id === p.id),
      attempts: subs.length, last_at: Math.max(...subs.map(s => s.submitted_at)),
    };
  }

  const Store = {
    mock: true,
    VERDICTS, STATUSES, CAUSES, LEVELS,

    async platforms() { return platform.slice(); },

    // problems answers the list, newest submission first. f: q (text in the
    // pid, title or a tag), platform, status, pending (true: only those).
    async problems(f) {
      f = f || {};
      const q = (f.q || "").trim().toLowerCase();
      return problem.map(row).filter(r =>
        (!f.platform || r.platform.id === f.platform) &&
        (!f.status || r.status === f.status) &&
        (!f.pending || r.pending) &&
        (!q || r.pid.toLowerCase().includes(q) || r.title.toLowerCase().includes(q) || r.tags.some(t => t.toLowerCase().includes(q)))
      ).sort((a, b) => b.last_at - a.last_at);
    },

    // problem answers one problem with its contest, submissions (newest
    // first) and review (an empty one when there is none yet).
    async problem(id) {
      const p = problem.find(x => x.id === id);
      if (!p) throw new Error(t("No such problem"));
      const rv = review.find(r => r.problem_id === id) || { problem_id: id, status: null, used_editorial: 0, minutes: null, notes: "", code: "" };
      return {
        ...row(p),
        contest: contest.find(c => c.id === p.contest_id) || null,
        submissions: submission.filter(s => s.problem_id === id).sort((a, b) => b.submitted_at - a.submitted_at),
        review: { ...rv, causes: causesOf(id) },
      };
    },

    // saveReview writes the student's review of one problem. status null
    // leaves it to the submissions.
    async saveReview(id, rv) {
      if (rv.status != null && !STATUSES.some(([v]) => v === rv.status)) throw new Error("Unknown status: " + rv.status);
      for (const c of rv.causes) if (!CAUSES.some(([v]) => v === c)) throw new Error("Unknown cause: " + c);
      const i = review.findIndex(r => r.problem_id === id);
      const next = { problem_id: id, status: rv.status, used_editorial: rv.used_editorial ? 1 : 0, minutes: rv.minutes, notes: rv.notes, code: rv.code, updated_at: Math.floor(Date.now() / 1000) };
      if (i >= 0) review[i] = next; else review.push(next);
      for (let j = review_cause.length - 1; j >= 0; j--) if (review_cause[j].problem_id === id) review_cause.splice(j, 1);
      for (const c of rv.causes) review_cause.push({ problem_id: id, cause: c });
      return Store.problem(id);
    },

    // overview answers the counts and lists the Overview page shows.
    async overview() {
      const rows = problem.map(row);
      return {
        total: rows.length,
        accepted: rows.filter(r => r.status === "ac" || r.status === "ac_editorial").length,
        pending: rows.filter(r => r.pending).sort((a, b) => b.last_at - a.last_at),
        recentSubs: submission.filter(s => s.submitted_at > now - 30 * DAY).length,
        byPlatform: platform.map(p => {
          const mine = rows.filter(r => r.platform.id === p.id);
          return { platform: p, total: mine.length, accepted: mine.filter(r => r.status === "ac" || r.status === "ac_editorial").length };
        }).filter(x => x.total > 0),
        accounts: await Store.accounts(),
      };
    },

    // accounts answers each account with its platform and its last import.
    async accounts() {
      return account.map(a => ({
        ...a, platform: platformOf(a.platform_id),
        last: import_run.filter(r => r.account_id === a.id).sort((x, y) => y.started_at - x.started_at)[0] || null,
        problems: new Set(submission.filter(s => s.account_id === a.id).map(s => s.problem_id)).size,
      }));
    },

    async imports() {
      return import_run.map(r => ({ ...r, platform: platformOf(r.platform_id), account: account.find(a => a.id === r.account_id) || null }))
        .sort((a, b) => b.started_at - a.started_at);
    },

    // setAccount adds or renames the account of a platform.
    async setAccount(platformId, handle) {
      handle = (handle || "").trim();
      if (!handle) throw new Error(t("Enter a handle"));
      const a = account.find(x => x.platform_id === platformId);
      if (a) { a.handle = handle; a.cursor = null; } else account.push({ id: account.length + 1, platform_id: platformId, handle, cursor: null, synced_at: null });
      return Store.accounts();
    },

    // sync pretends to fetch an account's new submissions: it records an
    // import that found none.
    async sync(accountId) {
      const a = account.find(x => x.id === accountId);
      const t = Math.floor(Date.now() / 1000);
      a.synced_at = t;
      import_run.push({ id: import_run.length + 1, account_id: a.id, platform_id: a.platform_id, kind: "sync", started_at: t, finished_at: t + 1, result: "ok", fetched: 0, added: 0, error: null });
      return Store.accounts();
    },

    // parseUrl names the platform and the problem id in a problem's link, or
    // answers null.
    parseUrl(url) {
      let m;
      if ((m = url.match(/codeforces\.com\/(?:problemset\/problem|contest)\/(\d+)\/(?:problem\/)?([A-Z]\d?)/i))) return { platform: "codeforces", pid: m[1] + m[2].toUpperCase() };
      if ((m = url.match(/atcoder\.jp\/contests\/[^/]+\/tasks\/([a-z0-9_]+)/i))) return { platform: "atcoder", pid: m[1] };
      if ((m = url.match(/luogu\.com\.cn\/problem\/([A-Z]+\d+)/i))) return { platform: "luogu", pid: m[1].toUpperCase() };
      for (const p of platform.filter(x => !x.builtin && x.base_url)) {
        if (url.startsWith(p.base_url) && (m = url.match(/\/p(?:roblem)?\/([^/?#]+)/))) return { platform: p.id, pid: m[1] };
      }
      return null;
    },

    // addManual adds one problem with one submission, as the Import page's
    // manual form gives them.
    async addManual(f) {
      if (!f.platform || !f.pid || !f.title) throw new Error(t("Platform, problem id and title are needed"));
      if (problem.some(p => p.platform_id === f.platform && p.pid === f.pid)) throw new Error(t("This problem is already in ALGOX"));
      if (!VERDICTS.includes(f.verdict)) throw new Error("Unknown verdict: " + f.verdict);
      add({ platform_id: f.platform, pid: f.pid, contest_id: null, title: f.title, url: f.url || null, diff_raw: null, diff_level: 0 }, [],
        [{ at: Math.floor(Date.now() / 1000), v: f.verdict, score: f.score ?? null, source: "manual" }]);
      return problem[problem.length - 1].id;
    },

    // parsePaste reads a table copied from an OJ's submissions page: one
    // row a line, cells split by tabs (or 2+ spaces). cols names each
    // column's field ("pid", "title", "verdict", "time", "" to skip).
    parsePaste(text, cols) {
      const lines = text.split(/\r?\n/).map(l => l.trim()).filter(Boolean);
      const cells = lines.map(l => l.split(/\t| {2,}/).map(c => c.trim()));
      return cells.map(cs => {
        const r = {};
        cols.forEach((name, i) => { if (name) r[name] = cs[i] || ""; });
        r.verdict = normVerdict(r.verdict || "");
        return r;
      }).filter(r => r.pid);
    },

    // importPaste adds parsed rows to a platform; a problem already there
    // gets the submission only.
    async importPaste(platformId, rows) {
      const t = Math.floor(Date.now() / 1000);
      const run = { id: import_run.length + 1, account_id: null, platform_id: platformId, kind: "paste", started_at: t, finished_at: t, result: "ok", fetched: rows.length, added: 0, error: null };
      import_run.push(run);
      for (const r of rows) {
        let p = problem.find(x => x.platform_id === platformId && x.pid === r.pid);
        const at = Date.parse(r.time) / 1000 || t;
        if (p && submission.some(s => s.problem_id === p.id && s.submitted_at === at && s.verdict === r.verdict)) continue;
        if (!p) {
          add({ platform_id: platformId, pid: r.pid, contest_id: null, title: r.title || r.pid, url: null, diff_raw: null, diff_level: 0 }, [], []);
          p = problem[problem.length - 1];
        }
        submission.push({ id: nextSub++, platform_id: platformId, remote_id: null, account_id: null, problem_id: p.id, submitted_at: at, verdict: r.verdict, verdict_raw: r.verdict, score: null, language: null, time_ms: null, memory_kb: null, in_contest: null, code: null, source: "paste", import_id: run.id });
        run.added++;
      }
      return run;
    },
  };

  // normVerdict maps a verdict as OJs write it to one of VERDICTS.
  function normVerdict(s) {
    const v = s.toUpperCase().replace(/[^A-Z]/g, "");
    if (["AC", "OK", "ACCEPTED"].includes(v) || s.includes("通过") && !s.includes("未")) return "AC";
    if (v.startsWith("WA") || v.startsWith("WRONG") || s.includes("答案错误") || s.includes("未通过")) return "WA";
    if (v.startsWith("TLE") || v.startsWith("TIME") || s.includes("超时")) return "TLE";
    if (v.startsWith("MLE") || v.startsWith("MEMORY") || s.includes("内存")) return "MLE";
    if (v.startsWith("RE") || v.startsWith("RUNTIME") || s.includes("运行错误")) return "RE";
    if (v.startsWith("CE") || v.startsWith("COMPIL") || s.includes("编译错误")) return "CE";
    return "OTHER";
  }

  window.Store = Store;
})();
