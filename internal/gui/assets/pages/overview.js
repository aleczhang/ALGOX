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

    el.append(
      ui.mockNote(),
      h("div", { class: "cards four" },
        stat("Problems", o.total),
        stat("Accepted", o.accepted),
        stat("To review", o.pending.length, "Not accepted, and no cause yet"),
        stat("Submissions, 30 days", o.recentSubs)),
      h("div", { class: "sec" }, t("To review")));

    const todo = h("div", { class: "card rows" });
    if (!o.pending.length) todo.append(h("div", { class: "note" }, t("Nothing to review. Every problem not accepted has a cause.")));
    for (const r of o.pending.slice(0, 8)) {
      todo.append(h("button", { type: "button", class: "row link-row", onclick: () => ui.openProblem(r.id) },
        h("div", { class: "l" },
          h("div", { class: "n" }, h("span", { class: "pid" }, r.pid), " ", r.title),
          h("div", { class: "d" }, r.platform.name, " · ", ui.ago(r.last_at), " · ", t("{n} submissions").replace("{n}", r.attempts))),
        h("div", { class: "r" }, ui.status(r.status), h("span", { class: "chev", "aria-hidden": "true" }, "›"))));
    }
    if (o.pending.length > 8) {
      todo.append(h("button", { type: "button", class: "row link-row", onclick: () => { App.ui.pendingOnly = true; App.show("problems"); } },
        h("div", { class: "l" }, h("div", { class: "n accent" }, t("All {n} to review").replace("{n}", o.pending.length)))));
    }
    el.append(todo);

    el.append(h("div", { class: "sec" }, t("By platform")),
      h("div", { class: "card rows" }, o.byPlatform.map(x => h("div", { class: "row" },
        h("div", { class: "l" }, h("div", { class: "n" }, x.platform.name)),
        h("div", { class: "r" },
          h("div", { class: "bar", title: x.accepted + " / " + x.total }, h("i", { style: "width:" + Math.round(100 * x.accepted / x.total) + "%" })),
          h("span", { class: "num" }, t("{a} of {n} accepted").replace("{a}", x.accepted).replace("{n}", x.total)))))));

    el.append(h("div", { class: "sec" }, t("Last sync")));
    const acc = h("div", { class: "card rows" });
    if (!o.accounts.length) acc.append(h("div", { class: "note" }, t("No account yet. Add one on the Import page.")));
    for (const a of o.accounts) {
      const ok = !a.last || a.last.result === "ok";
      acc.append(h("div", { class: "row" },
        h("div", { class: "l" }, h("div", { class: "n" }, a.platform.name, " · ", a.handle),
          h("div", { class: "d" }, a.last && !ok ? a.last.error : t("{n} new").replace("{n}", a.last ? a.last.added : 0))),
        h("div", { class: "r" }, h("span", { class: "dot " + (ok ? "ok" : "bad") }), h("span", { class: "muted" }, ui.ago(a.synced_at)))));
    }
    el.append(acc);
  },
});
