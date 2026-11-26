// Stats: what the work looks like over time and by kind — a year's worth of
// days (twelve weeks of them), the platforms, the difficulty levels, the
// results and the causes (docs/product/p1.md, 统计看板与热力图).
App.page({
  id: "stats",
  title: "Stats",
  group: "Practice",
  icon: '<path d="M2.5 13.5h11"/><path d="M4.5 11V7.5M8 11V3.5M11.5 11V5.5"/>',
  async render(el) {
    const { h, ui } = App;
    const st = await Store.stats();

    el.append(ui.dataNote(),
      h("div", { class: "cards four" },
        stat(h, "Submissions, 12 weeks", st.submissions),
        stat(h, "Problems", st.problems),
        stat(h, "Accepted", st.accepted),
        stat(h, "Pass rate", st.problems ? Math.round(100 * st.accepted / st.problems) + "%" : "—")));

    // The calendar: one column a week, Monday on top.
    const busiest = Math.max(1, ...st.heatmap.map(d => d.count));
    const grid = h("div", { class: "heat" },
      h("div", { class: "heat-days" }, st.heatmap.slice(-7).map(d => h("div", null,
        new Date(d.day * 1000).toLocaleDateString(undefined, { weekday: "short" }).slice(0, 1)))),
      h("div", { class: "heat-weeks" }, weeks(st, h).map(col => h("div", { class: "heat-col" }, col.map(d =>
        h("div", {
          class: "heat-cell" + (d.future ? " future" : ""),
          "data-level": d.count ? Math.min(4, 1 + Math.floor(4 * (d.count - 1) / busiest)) : 0,
          title: t("{n} submissions on {d}").replace("{n}", d.count).replace("{d}", ui.day(d.day)),
        }))))));
    el.append(h("div", { class: "sec" }, t("Submissions, last {n} weeks").replace("{n}", st.heatWeeks)),
      h("div", { class: "card" }, grid,
        h("div", { class: "heat-legend" },
          h("span", { class: "muted" }, t("Less")),
          [0, 1, 2, 3, 4].map(l => h("span", { class: "heat-cell", "data-level": l })),
          h("span", { class: "muted" }, t("More")))));

    el.append(h("div", { class: "sec" }, t("By platform")),
      h("div", { class: "card rows" }, st.byPlatform.length ? st.byPlatform.map(x =>
        h("div", { class: "row" },
          h("div", { class: "l" }, h("div", { class: "n" }, x.platform.name)),
          h("div", { class: "r" }, bar(h, x.accepted, x.total),
            h("span", { class: "num" }, t("{a} of {n} accepted").replace("{a}", x.accepted).replace("{n}", x.total)))))
        : h("div", { class: "note" }, t("No problem yet."))));

    el.append(h("div", { class: "sec" }, t("Pass rate by difficulty")),
      h("div", { class: "card rows" }, st.byLevel.length ? st.byLevel.map(x =>
        h("div", { class: "row" },
          h("div", { class: "l" }, h("div", { class: "n" }, ui.level(x.level))),
          h("div", { class: "r" }, bar(h, x.accepted, x.total),
            h("span", { class: "num" }, t("{a} of {n} accepted").replace("{a}", x.accepted).replace("{n}", x.total)))))
        : h("div", { class: "note" }, t("No problem with a difficulty yet."))));

    const totalVerdicts = st.byVerdict.reduce((n, v) => n + v.count, 0);
    el.append(h("div", { class: "sec" }, t("Results")),
      h("div", { class: "card rows" }, totalVerdicts ? st.byVerdict.map(v =>
        h("div", { class: "row" },
          h("div", { class: "l" }, h("div", { class: "n" }, v.verdict)),
          h("div", { class: "r" }, bar(h, v.count, totalVerdicts), h("span", { class: "num" }, String(v.count)))))
        : h("div", { class: "note" }, t("No submission yet."))));

    const totalCauses = st.byCause.reduce((n, c) => n + c.count, 0);
    el.append(h("div", { class: "sec" }, t("Causes")),
      h("div", { class: "card rows" }, totalCauses ? st.byCause.map(c =>
        h("div", { class: "row" },
          h("div", { class: "l" }, h("div", { class: "n" }, ui.causeLabel(c.cause))),
          h("div", { class: "r" }, bar(h, c.count, totalCauses), h("span", { class: "num" }, String(c.count)))))
        : h("div", { class: "note" }, t("No cause written yet."))));

    function stat(h, k, v) {
      return h("div", { class: "card stat" }, h("div", { class: "k" }, t(k)), h("div", { class: "v" }, v));
    }
    // bar is a proportion, like the Overview's platform split.
    function bar(h, part, whole) {
      return h("div", { class: "bar", title: part + " / " + whole },
        h("i", { style: "width:" + Math.round(100 * part / Math.max(1, whole)) + "%" }));
    }
  },
});

// weeks turns the flat calendar into a column a week.
function weeks(st, h) {
  const cols = [];
  let col = [];
  for (const d of st.heatmap) {
    col.push(d);
    if (col.length === 7) {
      cols.push(col);
      col = [];
    }
  }
  if (col.length) cols.push(col);
  return cols;
}
