// Review: today's queue. One problem at a time, with its last causes and
// notes, and three answers that decide when it comes back
// (docs/product/p1.md, 复习队列与间隔重复).
(function () {
  // The queue keeps its place while the page redraws.
  const state = { items: null, at: 0, answers: 0 };

  App.page({
    id: "review",
    title: "Review",
    group: "Practice",
    icon: '<path d="M13.5 3.5a5 5 0 1 0 0 9 5 5 0 0 0 0-9Z"/><path d="M3.5 13.5 7 10"/><path d="M2.5 10.5h4v4"/>',
    async render(el) {
      const { h, ui } = App;
      el.append(ui.dataNote());

      let items = state.items;
      if (!items) {
        items = await Store.review();
        state.items = items;
        state.at = 0;
        state.answers = 0;
      }
      const total = items.length;

      if (total === 0) {
        el.append(h("div", { class: "card" }, h("div", { class: "note" },
          state.answers
            ? t("Done for today: {n} reviewed.").replace("{n}", state.answers)
            : t("Nothing to review today. Problems you haven't passed join the queue the day after you review them."))));
        return;
      }
      if (state.at >= total) {
        el.append(h("div", { class: "card" }, h("div", { class: "note" },
          t("Done for today: {n} reviewed.").replace("{n}", state.answers))));
        return;
      }

      const item = items[state.at];
      const detail = await Store.problem(item.id);
      const causes = detail.review.causes;

      const answer = async grade => {
        try {
          await Store.grade(item.id, grade);
          state.at++;
          state.answers++;
          if (grade === "remembered" || grade === "hard") App.toast(t("Scheduled later"));
          App.render();
        } catch (e) { App.toast(e.message); }
      };
      // skip takes this one problem out of the review work for good: it leaves
      // today's queue and never comes back until it is put back on its page.
      const skip = async () => {
        try {
          await Store.setSkip(item.id, true);
          state.at++;
          App.toast(t("This problem is no longer reviewed"));
          App.render();
        } catch (e) { App.toast(e.message); }
      };

      el.append(
        h("div", { class: "review-head" },
          h("div", { class: "muted" }, t("{a} of {n} today").replace("{a}", state.at + 1).replace("{n}", total)),
          h("div", { class: "grow" }),
          item.last_at ? h("span", { class: "muted" }, t("Last reviewed {t}").replace("{t}", ui.ago(item.task.last_at))) : "",
          h("div", { class: "grow" }),
          h("button", { type: "button", class: "btn", onclick: skip }, t("Don't review this one")),
          item.url ? h("a", { class: "btn", href: item.url, target: "_blank", rel: "noopener" }, t("Open on {p}").replace("{p}", item.platform.name)) : ""),
        h("h1", null, h("span", { class: "pid" }, item.pid), " ", item.title),
        h("div", { class: "meta" },
          kv(h, ui, "Platform", item.platform.name),
          kv(h, ui, "Difficulty", ui.diff(item)),
          kv(h, ui, "Status", ui.status(item.status)),
          item.contest ? kv(h, ui, "Contest", item.contest.title) : "",
          item.tags.length ? kv(h, ui, "Tags", item.tags.join(" · ")) : ""),
        causes.length || detail.review.notes
          ? h("div", { class: "card rows" },
            causes.length ? h("div", { class: "row" },
              h("div", { class: "l" }, h("div", { class: "n" }, t("Causes"))),
              h("div", { class: "r" }, causes.map(c => h("span", { class: "chip on" }, t((Store.CAUSES.find(x => x[0] === c) || [, c])[1]))))) : "",
            detail.review.notes ? h("div", { class: "row col" },
              h("div", { class: "n" }, t("Notes")),
              h("div", { class: "d", html: escapeHTML(detail.review.notes) })) : "")
          : "",

        h("div", { class: "card rows" },
          h("div", { class: "row" }, h("div", { class: "l" }, h("div", { class: "n" }, t("Do you remember how to solve it?")),
            h("div", { class: "d" }, t("Forgot brings it back tomorrow; hard a bit later; remembered doubles the wait.")))),
          h("div", { class: "row end review-answers" },
            h("button", { type: "button", class: "btn", onclick: () => answer("forgot") }, t("Forgot")),
            h("button", { type: "button", class: "btn", onclick: () => answer("hard") }, t("Hard")),
            h("button", { type: "button", class: "btn primary", onclick: () => answer("remembered") }, t("Remembered")))));

      function kv(h, ui, k, v) { return h("div", { class: "kv" }, h("div", { class: "k" }, t(k)), h("div", { class: "v" }, v)); }
    },
  });

  // escapeHTML keeps a note's text from becoming markup.
  function escapeHTML(s) {
    return String(s).replace(/[&<>"']/g, c => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
  }

  // A new queue is fetched whenever the page is opened afresh.
  App.onShow = App.onShow || {};
  App.onShow.review = () => { state.items = null; };
})();
