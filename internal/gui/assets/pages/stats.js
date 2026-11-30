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

    // The calendar: a column a week, Monday at the top, months named
    // across the top and only three weekday marks, as GitHub does it.
    const busiest = Math.max(1, ...st.heatmap.map(d => d.count));
    const cols = weeks(st, h);
    const level = d => (d.count ? Math.min(4, 1 + Math.floor(4 * (d.count - 1) / busiest)) : 0);
    const monthName = d => new Date(d.day * 1000).toLocaleDateString(t.locale(), { month: "short" });
    const months = cols.map((col, i) => {
      const name = monthName(col[0]);
      return i === 0 || monthName(cols[i - 1][0]) !== name ? name : "";
    });
    const marks = { 0: "Mon", 2: "Wed", 4: "Fri" };
    const weekTotal = cols.length
      ? cols[cols.length - 1].reduce((n, d) => n + d.count, 0)
      : 0;
    const busyDays = st.heatmap.filter(d => d.count > 0).length;
    const busiestDay = Math.max(0, ...st.heatmap.map(d => d.count));

    const heat = h("div", { class: "card heat-card" },
      h("div", { class: "heat-head" },
        h("div", { class: "n" }, t("{n} submissions in {w} weeks").replace("{n}", st.submissions).replace("{w}", st.heatWeeks)),
        h("div", { class: "grow" }),
        h("div", { class: "heat-foot" },
          h("span", null, t("Less")),
          [0, 1, 2, 3, 4].map(l => h("span", { class: "heat-sw", "data-level": l })),
          h("span", null, t("More")))),
      // One grid lays the months, the weekday marks and the days out, so
      // the labels can't drift from the columns.
      h("div", { class: "heat-cal" },
        h("div", { class: "heat-months" }, months.map(m => h("span", null, m))),
        h("div", { class: "heat-marks" }, [0, 1, 2, 3, 4, 5, 6].map(r =>
          h("div", null, marks[r] ? t(marks[r]) : ""))),
        h("div", { class: "heat-grid" }, st.heatmap.map(d =>
          h("div", {
            class: "heat-cell" + (d.future ? " future" : "") + (isToday(d) ? " today" : ""),
            "data-level": level(d),
            title: t("{n} submissions on {d}").replace("{n}", d.count).replace("{d}", ui.day(d.day)),
          })))),
      h("div", { class: "heat-facts" },
        fact(h, weekTotal, "This week"),
        fact(h, busyDays, "Days with a submission"),
        fact(h, busiestDay, "Most in a day")));

    const totalVerdicts = st.byVerdict.reduce((n, v) => n + v.count, 0);
    const results = rows(h, st.byVerdict.map(v => ({
      name: v.verdict,
      part: v.count,
      whole: totalVerdicts,
      text: String(v.count),
    })), t("No submission yet."));

    el.append(h("div", { class: "stats-row" },
      h("div", null, h("div", { class: "sec" }, t("Submissions, last {n} weeks").replace("{n}", st.heatWeeks)), heat),
      h("div", null, h("div", { class: "sec" }, t("Results")), results)));

    el.append(h("div", { class: "sec" }, t("By platform")),
      rows(h, st.byPlatform.map(x => ({
        name: x.platform.name,
        part: x.accepted,
        whole: x.total,
        text: x.accepted + " / " + x.total,
        title: t("{a} of {n} accepted").replace("{a}", x.accepted).replace("{n}", x.total),
      })), t("No problem yet.")));

    el.append(h("div", { class: "sec" }, t("Pass rate by difficulty")),
      rows(h, st.byLevel.map(x => ({
        name: h("span", { class: ui.lv(x.level) }, ui.level(x.level)),
        lv: x.level,
        part: x.accepted,
        whole: x.total,
        text: x.accepted + " / " + x.total,
        title: t("{a} of {n} accepted").replace("{a}", x.accepted).replace("{n}", x.total),
      })), t("No problem with a difficulty yet.")));

    const totalCauses = st.byCause.reduce((n, c) => n + c.count, 0);
    el.append(h("div", { class: "sec" }, t("Causes")),
      rows(h, st.byCause.map(c => ({
        name: ui.causeLabel(c.cause),
        part: c.count,
        whole: totalCauses,
        text: String(c.count),
      })), t("No cause written yet.")));

    // rows is a card of proportions. The number column is as wide as the
    // longest number in the card (--num), so the bars line up row to row.
    function rows(h, items, empty) {
      if (!items.length) return h("div", { class: "card rows" }, h("div", { class: "note" }, empty));
      const width = Math.max(4, ...items.map(x => x.text.length));
      return h("div", { class: "card rows bar-rows", style: "--num:" + width + "ch" }, items.map(x =>
        h("div", { class: "row" },
          h("div", { class: "l" }, h("div", { class: "n" }, x.name)),
          h("div", { class: "r" },
            bar(h, x.part, x.whole, x.lv),
            h("span", { class: "num", title: x.title || null }, x.text)))));
    }

    function stat(h, k, v) {
      return h("div", { class: "card stat" }, h("div", { class: "k" }, t(k)), h("div", { class: "v" }, v));
    }
    // bar is a proportion, like the Overview's platform split. With a level it
    // is painted that level's colour: the bars answer "how much of this band",
    // and the bands already have colours.
    function bar(h, part, whole, level) {
      return h("div", { class: "bar", title: part + " / " + whole },
        h("i", { class: level != null ? "lv-fill" + level : null,
          style: "width:" + Math.round(100 * part / Math.max(1, whole)) + "%" }));
    }
  },
});

// fact is one number with its name, beside the calendar.
function fact(h, value, key) {
  return h("div", { class: "fact" }, h("div", { class: "v" }, value), h("div", { class: "k" }, t(key)));
}

// isToday marks the calendar's cell for today.
function isToday(d) {
  return !d.future && new Date(d.day * 1000).toDateString() === new Date().toDateString();
}

// weeks groups the flat calendar into one column a week, Monday first.
function weeks(st) {
  const cols = [];
  for (let i = 0; i < st.heatmap.length; i += 7) cols.push(st.heatmap.slice(i, i + 7));
  return cols;
}
