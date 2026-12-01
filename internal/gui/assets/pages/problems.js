// Problems: the list, searched and filtered, and one problem's detail, its
// submissions and the student's review. The detail opens in place of the
// list (App.ui.openProblem) and goes back to it with the filters kept.
(function () {
  const filter = { q: "", platform: "", status: "", pending: false, skipped: false, min_attempts: 0, levels: [] };
  let open = null;

  App.page({
    id: "problems",
    title: "Problems",
    group: "Practice",
    icon: '<rect x="2.5" y="2.5" width="11" height="11" rx="1.5"/><path d="M5 6h6M5 8.5h6M5 11h3.5"/>',
    render(el) {
      if (App.ui.opening != null) { open = App.ui.opening; App.ui.opening = null; }
      if (App.ui.pendingOnly) { Object.assign(filter, { q: "", platform: "", status: "", pending: true, skipped: false, min_attempts: 0, levels: [] }); App.ui.pendingOnly = false; open = null; }
      if (App.ui.planOnly) { Object.assign(filter, { q: "", platform: "", status: "planned", pending: false, skipped: false, min_attempts: 0, levels: [] }); App.ui.planOnly = false; open = null; }
      if (open != null) detail(el, open); else list(el);
    },
  });

  async function list(el) {
    const { h, ui } = App;
    const platforms = await Store.platforms();
    const body = h("div");
    const search = h("input", { class: "field search", type: "search", placeholder: t("Search problem id, title or tag"), value: filter.q, "aria-label": t("Search") });
    // Typing waits for a pause, and a draw that a newer one has overtaken
    // drops its rows: otherwise a slower, wider search could land last.
    let wait;
    search.addEventListener("input", () => { filter.q = search.value; clearTimeout(wait); wait = setTimeout(draw, 150); });

    // bar is lines of filters rather than one long row that wraps where it
    // likes: what and where (the search, the platform), how far it got (the
    // status and the two review switches), the eight levels, which need a line
    // of their own to keep their names readable at the window's narrowest, and
    // how many submissions it took — the list's own count, so the filter and
    // the column can't disagree. Each line is chosen to fit at 1120px.
    const bar = () => [
      h("div", { class: "toolbar" },
        search,
        App.seg([["", "All"], ...platforms.map(p => [p.id, p.name])], filter.platform, v => { filter.platform = v; redraw(); })),
      h("div", { class: "toolbar" },
        App.seg([["", "All"], ...Store.FILTER_STATUSES], filter.status, v => { filter.status = v; redraw(); }),
        // The two review switches answer what is left and what was taken out:
        // on together they would always be an empty list, so one clears the
        // other.
        h("button", { type: "button", class: "chip" + (filter.pending ? " on" : ""), "aria-pressed": String(filter.pending),
          onclick: () => { filter.pending = !filter.pending; if (filter.pending) filter.skipped = false; redraw(); } }, t("To review only")),
        h("button", { type: "button", class: "chip" + (filter.skipped ? " on" : ""), "aria-pressed": String(filter.skipped),
          onclick: () => { filter.skipped = !filter.skipped; if (filter.skipped) filter.pending = false; redraw(); } }, t("Skipped"))),
      h("div", { class: "toolbar" },
        h("div", { class: "muted" }, t("Difficulty")),
        ui.chips(Store.LEVELS.map((name, n) => [n, name, "", n]), filter.levels, draw)),
      h("div", { class: "toolbar" },
        h("div", { class: "muted" }, t("Submissions")),
        App.seg([["", "All"], ["2", "≥2"], ["3", "≥3"], ["5", "≥5"]], filter.min_attempts ? String(filter.min_attempts) : "",
          v => { filter.min_attempts = Number(v) || 0; redraw(); })),
    ];
    const top = h("div");
    const redraw = () => { top.replaceChildren(...bar()); draw(); };

    let seq = 0;
    async function draw() {
      const mine = ++seq;
      const rows = await Store.problems(filter);
      if (mine !== seq) return;
      // Planned problems have no submission to be newest by, and the point of
      // the list is "what can I do next": easiest first. Every other status
      // keeps the newest attempt first, as the route answers it.
      if (filter.status === "planned") {
        rows.sort((a, b) => (a.diff_level || 99) - (b.diff_level || 99) || a.pid.localeCompare(b.pid));
      }
      if (!rows.length) { body.replaceChildren(h("div", { class: "card" }, h("div", { class: "note" }, t("No problem matches.")))); return; }
      // The title column has no width: it takes what the others leave.
      const widths = [104, 0, 128, 148, 92, 132, 96];
      body.replaceChildren(h("div", { class: "card scroll-x" }, h("table", { class: "tbl wide" },
        h("colgroup", null, widths.map(w => h("col", w ? { style: "width:" + w + "px" } : null))),
        h("thead", null, h("tr", null, ["Platform", "Problem", "Difficulty", "Status", "Submissions", "Last submitted", "Reviewed"].map(c => h("th", null, t(c))))),
        h("tbody", null, rows.map(r => h("tr", { class: "click", tabindex: "0", onclick: () => App.ui.openProblem(r.id), onkeydown: e => e.key === "Enter" && App.ui.openProblem(r.id) },
          h("td", { class: "muted" }, r.platform.name),
          h("td", null, h("div", { class: "pt" }, h("span", { class: "pid" }, r.pid), r.title === r.pid ? "" : " " + r.title),
            r.tags.length ? h("div", { class: "tags" }, r.tags.slice(0, 3).join(" · ")) : ""),
          h("td", null, ui.diff(r)),
          h("td", null, ui.status(r.status)),
          h("td", { class: "num" }, r.attempts),
          h("td", { class: "muted num" }, ui.date(r.last_at)),
          h("td", null, r.skip ? h("span", { class: "muted" }, t("Skipped"))
            : r.pending ? h("span", { class: "st" }, h("span", { class: "dot warn" }), t("To review"))
              : r.reviewed ? t("Yes") : h("span", { class: "muted" }, "—"))))))),
        h("div", { class: "foot" }, t("{n} problems").replace("{n}", rows.length)));
    }

    el.append(ui.dataNote(), top, body);
    redraw();
  }

  async function detail(el, id) {
    const { h, ui } = App;
    let p;
    try { p = await Store.problem(id); } catch (e) { open = null; App.toast(e.message); App.render(); return; }
    document.getElementById("crumb").replaceChildren(
      h("button", { type: "button", class: "up", onclick: back }, t("Problems")), h("span", { class: "up" }, " / "), h("span", null, p.pid));

    // A planned problem has nothing to review: no attempt, no cause, no notes.
    // The page is the problem, the way out of the plan, and the link to it.
    if (p.status === "planned") {
      el.append(
        ui.dataNote(),
        h("div", { class: "head" },
          h("button", { type: "button", class: "btn", onclick: back }, "‹ ", t("Back")),
          h("div", { class: "grow" }),
          p.url ? App.link(p.url, t("Open on {p}").replace("{p}", p.platform.name), "btn") : "",
          ui.gap(p) ? refreshButton() : "",
          h("button", { type: "button", class: "btn", onclick: async () => {
            try {
              await Store.planRemove(id);
              App.toast(t("Removed from the plan"));
              open = null;
              App.render();
            } catch (e) { App.toast(e.message); }
          } }, t("Remove from the plan"))),
        h("h1", null, h("span", { class: "pid" }, p.pid), p.title === p.pid ? "" : " " + p.title),
        h("div", { class: "meta" },
          kv("Platform", p.platform.name),
          kv("Difficulty", ui.diff(p)),
          p.contest ? kv("Contest", p.contest.title) : "",
          p.tags.length ? kv("Tags", p.tags.join(" · ")) : ""),
        h("div", { class: "card" }, h("div", { class: "note" },
          ui.gap(p) ? t("Its title and difficulty were never read: the platform's catalogue has them.") : "",
          " ",
          t("Planned, and not attempted yet: it becomes a problem to review the moment a submission arrives."))));
      return;
    }

    const rv = { ...p.review, causes: p.review.causes.slice() };
    const row = (n, d, right) => h("div", { class: "row" },
      h("div", { class: "l" }, h("div", { class: "n" }, t(n)), d && h("div", { class: "d" }, t(d))), h("div", { class: "r" }, right));
    const minutes = h("input", { class: "field", type: "number", min: "0", max: "9999", value: rv.minutes ?? "", "aria-label": t("Minutes spent") });
    const notes = h("textarea", { class: "area", rows: "5", placeholder: t("Where you got stuck, and the right idea") }, rv.notes || "");
    const code = h("textarea", { class: "area code", rows: "8", spellcheck: "false", placeholder: t("Paste your final code") }, rv.code || "");
    const statusBox = h("span");
    const drawStatus = () => statusBox.replaceChildren(App.seg([["auto", "Auto"], ...Store.STATUSES], rv.status || "auto", v => { rv.status = v === "auto" ? null : v; drawStatus(); }));
    const editBox = h("span");
    const drawEdit = () => editBox.replaceChildren(App.seg([[0, "No"], [1, "Yes"]], rv.used_editorial ? 1 : 0, v => { rv.used_editorial = v; drawEdit(); }));
    drawStatus(); drawEdit();

    async function save() {
      try {
        await Store.saveReview(id, { ...rv, minutes: minutes.value === "" ? null : Number(minutes.value), notes: notes.value, code: code.value });
        App.toast(t("Saved"));
        App.render();
      } catch (e) { App.toast(e.message); }
    }

    // toggleSkip takes this problem out of the review work, or puts it back:
    // it leaves 待复盘 and the queue, and keeps everything else. The head's
    // button and the review card's row below both say the same thing.
    async function toggleSkip() {
      try {
        await Store.setSkip(id, !p.skip);
        App.toast(p.skip ? t("Reviewed again") : t("This problem is no longer reviewed"));
        App.render();
      } catch (e) { App.toast(e.message); }
    }

    el.append(
      ui.dataNote(),
      h("div", { class: "head" },
        h("button", { type: "button", class: "btn", onclick: back }, "‹ ", t("Back")),
        h("div", { class: "grow" }),
        ui.gap(p) ? refreshButton() : "",
        h("button", { type: "button", class: "btn", onclick: toggleSkip }, t(p.skip ? "Review this one again" : "Don't review this one")),
        p.url ? App.link(p.url, t("Open on {p}").replace("{p}", p.platform.name), "btn") : ""),
      h("h1", null, h("span", { class: "pid" }, p.pid), " ", p.title),
      p.skip ? h("div", { class: "banner" }, h("span", { class: "dot info" }),
        t("Out of the review work: it is not waiting to be reviewed, and it is not in today's queue. Its submissions, causes and notes are all still here.")) : "",
      h("div", { class: "meta" },
        kv("Platform", p.platform.name),
        kv("Difficulty", ui.diff(p)),
        kv("Status", ui.status(p.status)),
        // A pass after three rejections is one to explain, and the count is
        // what says so (docs/product/p0.md, 待复盘).
        p.failed_before_ac > 0 ? kv("Rejected before the AC", t("{n} times").replace("{n}", p.failed_before_ac)) : "",
        p.contest ? kv("Contest", p.contest.title) : "",
        p.tags.length ? kv("Tags", p.tags.join(" · ")) : ""),

      h("div", { class: "sec" }, t("Submissions")),
      h("div", { class: "card" }, h("table", { class: "tbl" },
        h("thead", null, h("tr", null, ["Submitted", "Verdict", "Language", "Run time", "When", "Source"].map(c => h("th", null, t(c))))),
        h("tbody", null, p.submissions.map(s => h("tr", null,
          h("td", { class: "num" }, ui.date(s.submitted_at)),
          h("td", null, ui.verdict(s)),
          h("td", { class: "muted" }, s.language || "—"),
          h("td", { class: "num muted" }, s.time_ms != null ? s.time_ms + " ms" : "—"),
          h("td", { class: "muted" }, s.in_contest == null ? "—" : t(s.in_contest ? "In contest" : "Not in contest")),
          h("td", { class: "muted" }, t({ api: "Synced", paste: "Pasted", manual: "Manual" }[s.source]))))))),

      h("div", { class: "sec" }, t("Review notes")),
      h("div", { class: "card rows" },
        row("Status", "Auto follows the submissions", statusBox),
        row("Read the editorial", null, editBox),
        row("Minutes spent", null, minutes),
        h("div", { class: "row col" }, h("div", { class: "n" }, t("Causes")), ui.chips(Store.CAUSES, rv.causes)),
        h("div", { class: "row col" }, h("div", { class: "n" }, t("Notes")), notes),
        h("div", { class: "row col" }, h("div", { class: "n" }, t("Code")), code),
        h("div", { class: "row end" }, h("button", { type: "button", class: "btn primary", onclick: save }, t("Save review")))));

    // refreshButton reads this problem's catalogue entry again, in place.
    function refreshButton() {
      return h("button", { type: "button", class: "btn", onclick: async () => {
        try {
          const r = await Store.refreshProblem(id);
          if (r.note) App.toast(r.note);
          else App.toast(t("Read again"));
          App.render();
        } catch (e) { App.toast(e.message); }
      } }, t("Refresh the problem's details"));
    }

    function kv(k, v) { return h("div", { class: "kv" }, h("div", { class: "k" }, t(k)), h("div", { class: "v" }, v)); }
  }

  function back() { open = null; App.render(); }
})();
