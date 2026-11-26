// Store is the pages' only way to the data: problems, submissions, reviews,
// accounts and imports, from algox.db through /api/* (internal/gui/data.go,
// internal/store). The kinds below are the values the schema allows; Go
// checks them too. Pasted tables and links are still read here.
(function () {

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
  const LEVELS = ["Unknown", "Entry", "Junior−", "Junior", "Junior+/Senior−", "Senior", "Senior+/Provincial−", "Provincial/NOI−", "NOI/NOI+/CTSC"];

  // known is the platforms as last fetched, for parseUrl.
  let known = [];
  const api = (path, body) => App.api(path, body);

  const Store = {
    VERDICTS, STATUSES, CAUSES, LEVELS,

    async platforms() { known = await api("/api/platforms"); return known; },

    // addPlatform adds a platform of the user's own and answers it.
    async addPlatform(name) { return api("/api/platforms", { name, engine: "", base_url: "" }); },

    // problems answers the list, newest submission first. f: q (text in the
    // pid, title or a tag), platform, status, pending (true: only those).
    async problems(f) {
      f = f || {};
      const q = new URLSearchParams();
      if (f.q) q.set("q", f.q);
      if (f.platform) q.set("platform", f.platform);
      if (f.status) q.set("status", f.status);
      if (f.pending) q.set("pending", "1");
      return api("/api/problems?" + q);
    },

    // problem answers one problem with its contest, submissions (newest
    // first) and review (an empty one when there is none yet).
    async problem(id) { return api("/api/problems/" + id); },

    // saveReview writes the student's review of one problem. status null
    // leaves it to the submissions.
    async saveReview(id, rv) {
      return api("/api/problems/" + id + "/review", {
        status: rv.status ?? null, used_editorial: !!rv.used_editorial, minutes: rv.minutes ?? null,
        notes: rv.notes || "", code: rv.code || "", causes: rv.causes || [],
      });
    },

    // stats answers the statistics page: the calendar, platforms, levels,
    // results and causes.
    async stats() { return api("/api/stats"); },

    // review answers the problems due today, longest overdue first.
    async review() { return api("/api/review"); },

    // grade records how a problem went: forgot, hard or remembered, and
    // answers its new task. Reaching 60 days masters it out of the queue.
    async grade(id, grade) { return api("/api/review/" + id + "/grade", { grade }); },

    // overview answers the counts and lists the Overview page shows:
    // pending holds the newest 8, pendingCount counts them all.
    async overview() { return api("/api/overview"); },

    // accounts answers each account with its platform and its last import.
    async accounts() { return api("/api/accounts"); },

    async imports() { return api("/api/imports"); },

    // setAccount adds the platform's account with handle; a new handle is a
    // new account, and the old one keeps its submissions.
    async setAccount(platformId, handle) {
      handle = (handle || "").trim();
      if (!handle) throw new Error(t("Enter a handle"));
      return api("/api/accounts", { platform: platformId, handle });
    },

    // luoguCookie says whether a Luogu session cookie is saved, and its uid.
    async luoguCookie() { return api("/api/luogu/cookie"); },
    // setLuoguCookie checks a pasted cookie against Luogu and saves it.
    async setLuoguCookie(cookie) { return api("/api/luogu/cookie", { cookie }); },
    // clearLuoguCookie forgets it.
    async clearLuoguCookie() {
      const r = await fetch("/api/luogu/cookie", { method: "DELETE" });
      if (!r.ok) throw new Error((await r.text()).trim() || r.statusText);
      return r.json();
    },

    // sync starts an account's sync in the background and answers its
    // import's id; the import list shows it running until it ends.
    async sync(accountId) { return (await api("/api/accounts/" + accountId + "/sync", {})).run; },

    // parseUrl names the platform and the problem id in a problem's link, or
    // answers null.
    parseUrl(url) {
      let m;
      if ((m = url.match(/codeforces\.com\/(?:problemset\/problem|contest)\/(\d+)\/(?:problem\/)?([A-Z]\d?)/i))) return { platform: "codeforces", pid: m[1] + m[2].toUpperCase() };
      if ((m = url.match(/atcoder\.jp\/contests\/[^/]+\/tasks\/([a-z0-9_]+)/i))) return { platform: "atcoder", pid: m[1] };
      if ((m = url.match(/luogu\.com\.cn\/problem\/([A-Z]+\d+)/i))) return { platform: "luogu", pid: m[1].toUpperCase() };
      for (const p of known.filter(x => !x.builtin && x.base_url)) {
        if (url.startsWith(p.base_url) && (m = url.match(/\/p(?:roblem)?\/([^/?#]+)/))) return { platform: p.id, pid: m[1] };
      }
      return null;
    },

    // addManual adds one problem with one submission, as the Import page's
    // manual form gives them, and answers the problem's id. A problem
    // already there gets the submission only.
    async addManual(f) {
      if (!f.platform || !f.pid) throw new Error(t("Platform, problem id and title are needed"));
      const r = await api("/api/import/manual", { platform: f.platform, pid: f.pid, title: f.title || "", url: f.url || "", verdict: f.verdict, score: f.score ?? null });
      return r.id;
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
        r.verdict_raw = r.verdict || "";
        r.verdict = normVerdict(r.verdict_raw);
        return r;
      }).filter(r => r.pid);
    },

    // importPaste adds parsed rows to a platform and answers the import. A
    // row whose time can't be read fails the whole import, naming the row.
    async importPaste(platformId, rows) {
      const r = await api("/api/import/paste", {
        platform: platformId,
        rows: rows.map(x => ({ pid: x.pid, title: x.title || "", verdict: x.verdict, verdict_raw: x.verdict_raw || "", submitted_at: Math.floor(Date.parse(x.time) / 1000) || 0, score: null })),
      });
      return { ...r.run, added_problems: r.added_problems };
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
