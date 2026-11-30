// Overview: what there is to do now. The counts, the problems still to
// review, each platform's share and each account's last sync.
App.page({
  id: "overview",
  title: "Overview",
  group: "Practice",
  icon: '<path d="M2.5 7.2 8 2.5l5.5 4.7V13a.5.5 0 0 1-.5.5H10V10H6v3.5H3a.5.5 0 0 1-.5-.5Z"/>',
  async render(el) {
    const { h, ui } = App;
    const o = await Store.overview();
    const stat = (k, v, d) => h("div", { class: "card stat" }, h("div", { class: "k" }, t(k)), h("div", { class: "v" }, v), d ? h("div", { class: "d" }, t(d)) : "");
    // Today's queue is the page's first thing to do, so it opens it.
    const dueStat = v => h("button", { type: "button", class: "card stat link-stat", onclick: () => App.show("review") },
      h("div", { class: "k" }, t("Due today")), h("div", { class: "v" }, v),
      h("div", { class: "d" }, v ? t("How many are due today") : t("Nothing due today")));

    // The plan is nothing to review and nothing done: it opens the list
    // filtered to it, the way the queue's card opens the queue.
    const planStat = h("button", { type: "button", class: "card stat link-stat", onclick: () => App.ui.showPlan() },
      h("div", { class: "k" }, t("Planned")), h("div", { class: "v" }, o.planned),
      h("div", { class: "d" }, o.planned ? t("Waiting for you to start") : t("Nothing planned")));

    el.append(
      ui.dataNote(),
      h("div", { class: "cards five" },
        dueStat(o.dueCount),
        stat("Problems", o.total),
        stat("Accepted", o.accepted),
        stat("To review", o.pendingCount, "Not explained yet: not passed, or passed only after a struggle"),
        planStat),
      h("div", { class: "sec" }, t("To review")));

    const todo = h("div", { class: "card rows" });
    if (!o.pending.length) todo.append(h("div", { class: "note" }, t("Nothing to explain: everything that could use a review has a cause.")));
    for (const r of o.pending) {
      todo.append(h("button", { type: "button", class: "row link-row", onclick: () => ui.openProblem(r.id) },
        h("div", { class: "l" },
          h("div", { class: "n" }, h("span", { class: "pid" }, r.pid), " ", r.title),
          h("div", { class: "d" }, r.platform.name, " · ", ui.ago(r.last_at), " · ", t("{n} submissions").replace("{n}", r.attempts))),
        h("div", { class: "r" }, ui.status(r.status), h("span", { class: "chev", "aria-hidden": "true" }, "›"))));
    }
    if (o.pendingCount > o.pending.length) {
      todo.append(h("button", { type: "button", class: "row link-row", onclick: () => { App.ui.pendingOnly = true; App.show("problems"); } },
        h("div", { class: "l" }, h("div", { class: "n accent" }, t("All {n} to review").replace("{n}", o.pendingCount)))));
    }
    el.append(todo);

    const split = o.byPlatform.map(x => x.accepted + " / " + x.total);
    el.append(h("div", { class: "sec" }, t("By platform")),
      h("div", { class: "card rows bar-rows", style: "--num:" + Math.max(4, ...split.map(s => s.length)) + "ch" },
        o.byPlatform.map((x, i) => h("div", { class: "row" },
          h("div", { class: "l" }, h("div", { class: "n" }, x.platform.name)),
          h("div", { class: "r" },
            h("div", { class: "bar", title: t("{a} of {n} accepted").replace("{a}", x.accepted).replace("{n}", x.total) },
              h("i", { style: "width:" + Math.round(100 * x.accepted / Math.max(1, x.total)) + "%" })),
            h("span", { class: "num", title: t("{a} of {n} accepted").replace("{a}", x.accepted).replace("{n}", x.total) }, split[i]))))));

    el.append(h("div", { class: "sec" }, t("Last sync")));
    const acc = h("div", { class: "card rows" });
    if (!o.accounts.length) acc.append(h("div", { class: "note" }, t("No account yet. Add one on the Import page.")));
    for (const a of o.accounts) {
      const busy = a.last && a.last.result === "running";
      const ok = !a.last || a.last.result !== "failed";
      acc.append(h("div", { class: "row" },
        h("div", { class: "l" }, h("div", { class: "n" }, a.platform.name, " · ", a.handle),
          h("div", { class: "d" }, busy ? t("Syncing…") : !ok ? a.last.error : t("{n} new").replace("{n}", a.last ? a.last.added : 0))),
        h("div", { class: "r" }, h("span", { class: "dot " + (busy ? "warn" : ok ? "ok" : "bad") }), h("span", { class: "muted" }, ui.ago(a.synced_at)))));
    }
    el.append(acc);
  },
});
