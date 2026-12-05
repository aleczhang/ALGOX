// Store is the pages' only way to the data: problems, submissions, reviews,
// accounts and imports, from algox.db through /api/* (internal/gui/data.go,
// internal/store). The kinds below are the values the schema allows; Go
// checks them too. A pasted problem link is read by Go, which knows each
// platform's address.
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
  // What the list can filter by: the statuses a review can hold, plus the three
  // the list works out for itself — the plan, 待复盘 and 已跳过 — which are never
  // stored as a review but are what the list's column shows.
  const FILTER_STATUSES = [...STATUSES, ["pending", "To review"], ["planned", "Planned"], ["skipped", "Skipped"]];

  const api = (path, body) => App.api(path, body);

  const Store = {
    VERDICTS, STATUSES, FILTER_STATUSES, CAUSES, LEVELS,

    async platforms() { return api("/api/platforms"); },

    // problems answers the list, newest submission first. f: q (text in the
    // pid, title or a tag), platform, status, pending (true: only those),
    // levels (any of these diff_levels; none is every level).
    async problems(f) {
      f = f || {};
      const q = new URLSearchParams();
      if (f.q) q.set("q", f.q);
      if (f.platform) q.set("platform", f.platform);
      if (f.status) q.set("status", f.status);
      if (f.min_attempts > 1) q.set("min_attempts", f.min_attempts);
      for (const l of f.levels || []) q.append("level", l);
      return api("/api/problems?" + q);
    },

    // planPreview reads pasted lines — a problem's address, or "platform pid" —
    // and answers what they would add: {items, failed}. It writes nothing.
    async planPreview(links) { return api("/api/plan/preview", { links }); },

    // planAdd does the same and puts the problems in the plan. A problem that
    // was already planned is counted, not moved.
    async planAdd(links) { return api("/api/plan/add", { links }); },

    // planGaps answers the planned problems whose own catalogue has not been
    // read yet: they have no title, or their id standing in for one.
    async planGaps() { return api("/api/plan/gaps"); },

    // refreshProblem reads one problem's catalogue entry again and answers
    // {problem, note}. Nothing is written when the catalogue has nothing.
    async refreshProblem(id) { return api("/api/problems/" + id + "/refresh", {}); },

    // planRemove takes a problem out of the plan. One that was only planned is
    // deleted rather than left behind.
    async planRemove(id) { return api("/api/plan/" + id + "/remove", {}); },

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

    // setSkip takes one problem out of the review work, or puts it back. It
    // answers the problem as the list now shows it.
    async setSkip(id, skip) { return api("/api/problems/" + id + "/skip", { skip: !!skip }); },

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

    // parseLink names the platform and the problem id in a problem's link,
    // or answers null. Go reads it, because it knows each platform's shape.
    async parseLink(url) { return api("/api/link?" + new URLSearchParams({ url })); },

    // addManual adds one problem with one submission, as the Import page's
    // manual form gives them, and answers the problem's id. A problem
    // already there gets the submission only.
    async addManual(f) {
      if (!f.platform || !f.pid) throw new Error(t("Platform, problem id and title are needed"));
      const r = await api("/api/import/manual", { platform: f.platform, pid: f.pid, title: f.title || "", url: f.url || "", verdict: f.verdict, score: f.score ?? null });
      return r.id;
    },
  };

  window.Store = Store;
})();
