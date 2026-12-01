// Small pieces the practice pages share: dates, a problem's status and
// verdicts, the banner when the data can't be used, chips, and opening a problem from another
// page.
(function () {
  const { h } = App;
  const ui = {
    // date shows a Unix time as 2026-05-01 14:03.
    date(sec) {
      if (!sec) return "—";
      const d = new Date(sec * 1000), p = n => String(n).padStart(2, "0");
      return d.getFullYear() + "-" + p(d.getMonth() + 1) + "-" + p(d.getDate()) + " " + p(d.getHours()) + ":" + p(d.getMinutes());
    },

    // day shows a Unix time's date as 2026-05-01.
    day(sec) {
      const d = new Date(sec * 1000), p = n => String(n).padStart(2, "0");
      return d.getFullYear() + "-" + p(d.getMonth() + 1) + "-" + p(d.getDate());
    },

    // ago shows a Unix time as how long ago it was.
    ago(sec) {
      if (!sec) return t("Never");
      const s = Math.max(0, Date.now() / 1000 - sec);
      if (s < 3600) return t("{n} min ago").replace("{n}", Math.max(1, Math.round(s / 60)));
      if (s < 86400) return t("{n} h ago").replace("{n}", Math.round(s / 3600));
      return t("{n} d ago").replace("{n}", Math.round(s / 86400));
    },

    statusLabel(v) { return t((Store.FILTER_STATUSES.find(s => s[0] === v) || [, v])[1]); },
    causeLabel(v) { return t((Store.CAUSES.find(s => s[0] === v) || [, v])[1]); },
    level(n) { return t(Store.LEVELS[n] || "Unknown"); },

    // lv is a level's class for its colour: the eight levels are Luogu's own,
    // so they are painted Luogu's colours (app.css, --lv0 to --lv8), and the
    // same level is the same colour whatever platform it came from. The name
    // is printed as a solid pill of that colour, the way Luogu prints it.
    lv(n) { return "lv" + (n >= 0 && n <= 8 ? n : 0); },
    pill(n) { return h("span", { class: "diff lvbg" + (n >= 0 && n <= 8 ? n : 0) }, ui.level(n)); },

    // status is a problem's status: a dot of its color and its name.
    status(v) {
      const tone = { ac: "ok", ac_editorial: "info", partial: "warn", failed: "bad", planned: "" }[v];
      return h("span", { class: "st" }, h("span", { class: "dot " + tone }), ui.statusLabel(v));
    },

    // verdict is a submission's verdict, with its score when it has one.
    verdict(s) {
      const tone = s.verdict === "AC" ? "ok" : s.score > 0 ? "warn" : "bad";
      return h("span", { class: "st" }, h("span", { class: "dot " + tone }), s.verdict, s.score != null && s.verdict !== "AC" ? " · " + s.score : "");
    },

    // diff is a problem's level as a pill of its colour, and the platform's own
    // difficulty beside it in the quiet grey.
    diff(r) {
      if (!r.diff_level && !r.diff_raw) return h("span", { class: "muted" }, "—");
      return h("span", { class: "diff-row" },
        ui.pill(r.diff_level),
        r.diff_raw && r.platform.id !== "luogu" && Number(r.diff_raw) >= 0 ? h("span", { class: "muted" }, r.diff_raw) : "");
    },

    // gap says whether a problem's own catalogue was never read: it has no
    // title, or its id standing in for one. A refresh is what fills it in.
    gap(r) { return !r.title || r.title === r.pid; },

    // menu is a filter that opens a small panel of choices behind a summary
    // button. <details> brings the open state and the keyboard behaviour;
    // closing on a click elsewhere and on Escape is ours, since <details> does
    // neither. `multi` keeps the panel open while picking, because a set of
    // difficulties is chosen one at a time.
    //   summary() -> text on the button, recomputed after every pick
    //   options() -> [{value, label, on, dot}] (dot is a level's colour class)
    menu(summary, options, onpick, multi) {
      const det = h("details", { class: "menu" });
      const panel = h("div", { class: "menu-panel", role: "menu" });
      const btn = h("summary", { class: "menu-btn" });
      const draw = () => {
        btn.replaceChildren(summary(), h("span", { class: "menu-arrow", html: "&#9662;" }));
        panel.replaceChildren(...options().map(o => h("button", {
          type: "button", class: "menu-i" + (o.on ? " on" : ""),
          role: multi ? "menuitemcheckbox" : "menuitemradio", "aria-checked": String(!!o.on),
          onclick: () => { onpick(o.value); draw(); if (!multi) det.open = false; },
        }, o.dot ? h("span", { class: "dot " + o.dot }) : "", h("span", { class: "grow" }, o.label),
          h("span", { class: "tick" }, o.on ? "✓" : ""))));
      };
      det.append(btn, panel);
      // <details> stays open until its summary is clicked again, so a click
      // outside it and Escape close it here.
      const away = e => { if (!det.contains(e.target)) det.open = false; };
      det.addEventListener("toggle", () => {
        if (det.open) document.addEventListener("pointerdown", away);
        else document.removeEventListener("pointerdown", away);
      });
      det.addEventListener("keydown", e => { if (e.key === "Escape") det.open = false; });
      draw();
      return det;
    },

    // chips is a row of toggles; picked is an array changed in place. An
    // option is [value, label], or [value, label, num] to show a number first
    // (a level's 1-8), because the names alone are long and easy to confuse;
    // [value, label, num, level] also puts a dot of that level's colour in
    // front, which is how the difficulty filters say which level is which.
    chips(options, picked, onchange) {
      const box = h("div", { class: "chips" });
      const draw = () => box.replaceChildren(...options.map(([v, label, num, level]) => h("button", {
        type: "button", class: "chip" + (picked.includes(v) ? " on" : ""), "aria-pressed": String(picked.includes(v)),
        onclick: () => { const i = picked.indexOf(v); if (i >= 0) picked.splice(i, 1); else picked.push(v); draw(); onchange && onchange(); },
      }, level != null && level !== "" ? h("span", { class: "dot " + ui.lv(level) }) : "", num ? h("span", { class: "num" }, num) : "", t(label))));
      draw();
      return box;
    },

    // dataNote says why algox.db can't be used, when it can't.
    dataNote() {
      const why = App.state && App.state.dataProblem;
      return why ? h("div", { class: "banner" }, h("span", { class: "dot bad" }), t("The data can't be used: {e}").replace("{e}", why)) : "";
    },

    // showPlan opens the Problems page filtered to the plan.
    showPlan() {
      ui.planOnly = true;
      if (App.view === "problems") App.render(); else App.show("problems");
    },

    // openProblem shows a problem's detail on the Problems page.
    openProblem(id) {
      ui.opening = id;
      if (App.view === "problems") App.render(); else App.show("problems");
    },
  };
  App.ui = ui;
})();
