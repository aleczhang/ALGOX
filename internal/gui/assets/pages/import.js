// Import: platform accounts and their sync, a table pasted from an OJ that
// has no API, problems planned for later, one problem added by hand, and the
// log of past imports.
(function () {
  // The paste box keeps its text and columns while the page redraws.
  const paste = { platform: "", newName: "", text: "", cols: ["pid", "title", "verdict", "time"] };
  // The plan box keeps its text and the last check while the page redraws.
  const plan = { text: "", checked: null, done: null };
  // A bulk refresh runs one problem at a time (a Luogu page is a second each),
  // so it reports where it is and keeps going while the page redraws.
  const gaps = { total: 0, done: 0, failed: 0, running: false, note: "" };
  const FIELDS = [["", "Skip"], ["pid", "Problem id"], ["title", "Title"], ["verdict", "Verdict"], ["time", "Time"]];

  // Luogu needs a session cookie to read records, so one is pasted here;
  // it is kept in a file of its own, never in the database. cookieOpen
  // keeps the paste box open while the page redraws.
  let cookieOpen = false;
  function luoguCookieBox(h, run) {
    const text = h("textarea", { class: "area code", rows: "3", spellcheck: "false",
      placeholder: t("Paste _uid=…; __client_id=… from luogu.com.cn's cookies") });
    return h("div", { class: "row col" },
      h("div", { class: "n" }, t("Luogu cookie")),
      h("div", { class: "d" }, t("In the browser: DevTools › Application › Cookies. Kept in a file only you can read, never in the database.")),
      text,
      h("div", { class: "row end" },
        h("button", { type: "button", class: "btn", onclick: () => { cookieOpen = false; App.render(); } }, t("Cancel")),
        h("button", { type: "button", class: "btn", onclick: run(async () => { await Store.clearLuoguCookie(); cookieOpen = false; App.toast(t("Cookie cleared")); App.render(); }) }, t("Clear")),
        h("button", { type: "button", class: "btn primary", onclick: run(async () => {
          await Store.setLuoguCookie(text.value);
          cookieOpen = false;
          App.toast(t("Cookie saved"));
          App.render();
        }) }, t("Save"))));
  }

  App.page({
    id: "import",
    title: "Import",
    group: "Data",
    icon: '<path d="M8 2.5v7.5M5 7l3 3 3-3"/><path d="M2.5 10.5v2a1 1 0 0 0 1 1h9a1 1 0 0 0 1-1v-2"/>',
    async render(el) {
      const { h, ui } = App;
      const [platforms, accounts, runs, luoguCookie] = await Promise.all([Store.platforms(), Store.accounts(), Store.imports(), Store.luoguCookie()]);
      const row = (n, d, right) => h("div", { class: "row" },
        h("div", { class: "l" }, h("div", { class: "n" }, n), d && h("div", { class: "d" }, d)), h("div", { class: "r" }, right));
      const run = fn => async () => { try { await fn(); } catch (e) { App.toast(e.message); } };

      el.append(ui.dataNote(), h("div", { class: "sec" }, t("Accounts")));
      const box = h("div", { class: "card rows" });
      for (const id of ["codeforces", "atcoder", "luogu"]) {
        const p = platforms.find(x => x.id === id);
        // P0 shows one account a platform: the newest.
        const a = accounts.filter(x => x.platform.id === id).at(-1);
        const handle = h("input", { class: "field wide", value: a ? a.handle : id === "luogu" && luoguCookie.saved ? luoguCookie.uid : "",
          placeholder: id === "luogu" ? t("Luogu user id") : t("Handle"), "aria-label": t("Handle") });
        const busy = a && a.last && a.last.result === "running";
        const ok = !a || !a.last || a.last.result !== "failed";
        const hint = id === "luogu" ? t("Enter your Luogu user id, and paste a cookie") : t("Enter a handle to import every past submission");
        box.append(row(p.name,
          a ? [h("span", { class: "dot " + (busy ? "warn" : ok ? "ok" : "bad") }), " ",
            busy ? t("Syncing…") : ok ? t("Synced {t}, {n} problems").replace("{t}", ui.ago(a.synced_at)).replace("{n}", a.problems) : a.last.error]
            : hint,
          [handle,
            id === "luogu" ? h("div", { class: "luogu-cookie" },
              h("span", { class: "dot " + (luoguCookie.saved ? "ok" : "warn") }), " ",
              luoguCookie.saved ? t("Cookie saved") : t("No cookie"),
              h("button", { type: "button", class: "btn", onclick: () => { cookieOpen = !cookieOpen; App.render(); } },
                luoguCookie.saved ? t("Replace cookie") : t("Paste cookie"))) : "",
            h("button", { type: "button", class: "btn", onclick: run(async () => { await Store.setAccount(id, handle.value); App.toast(t("Saved")); App.render(); }) }, t("Save")),
            a ? h("button", { type: "button", class: "btn primary", disabled: busy, onclick: run(async () => { await Store.sync(a.id); App.toast(t("Syncing…")); App.render(); }) }, busy ? t("Syncing…") : t("Sync")) : ""]));
      }
      if (cookieOpen) box.append(luoguCookieBox(h, run));
      // While a sync runs, look again every 2 seconds until it ends.
      if (runs.some(r => r.result === "running")) {
        setTimeout(() => { if (App.view === "import") App.render(); }, 2000);
      }
      el.append(box);

      // paste: a table copied from an OJ's submissions page
      el.append(h("div", { class: "sec" }, t("Paste from an OJ")));
      const custom = platforms.filter(p => !p.builtin);
      if (!custom.some(p => p.id === paste.platform)) paste.platform = custom.length ? custom[0].id : "";
      const newName = h("input", { class: "field wide", value: paste.newName, placeholder: t("New platform"), "aria-label": t("New platform") });
      newName.addEventListener("input", () => { paste.newName = newName.value; });
      const addPlatform = h("button", { type: "button", class: "btn", onclick: run(async () => {
        const p = await Store.addPlatform(newName.value);
        paste.platform = p.id;
        paste.newName = "";
        App.render();
      }) }, t("Add"));
      const text = h("textarea", { class: "area code", rows: "5", spellcheck: "false", placeholder: t("Copy the table on the OJ's submissions page and paste it here") }, paste.text);
      const cols = h("div", { class: "cols" });
      const preview = h("div");
      const drawPaste = () => {
        paste.text = text.value;
        const first = paste.text.split(/\r?\n/).find(l => l.trim());
        const n = first ? first.trim().split(/\t| {2,}/).length : 0;
        while (paste.cols.length < n) paste.cols.push("");
        cols.replaceChildren(...paste.cols.slice(0, n).map((c, i) => h("div", { class: "col-pick" },
          h("div", { class: "k" }, t("Column {n}").replace("{n}", i + 1)),
          App.seg(FIELDS, c, v => { paste.cols[i] = v; drawPaste(); }))));
        const rows = n ? Store.parsePaste(paste.text, paste.cols.slice(0, n)) : [];
        preview.replaceChildren(rows.length ? h("table", { class: "tbl" },
          h("thead", null, h("tr", null, ["Problem id", "Title", "Verdict", "Time"].map(c => h("th", null, t(c))))),
          h("tbody", null, rows.slice(0, 6).map(r => h("tr", null,
            h("td", { class: "pid" }, r.pid), h("td", null, r.title || "—"), h("td", null, ui.verdict(r)), h("td", { class: "muted num" }, r.time || "—"))))) : "");
        preview.rows = rows;
      };
      text.addEventListener("input", drawPaste);
      const sample = "1005\t树的直径\tAccepted\t2026-05-02 19:20\n1006\t拓扑排序\tWrong Answer\t2026-05-02 20:05";
      el.append(h("div", { class: "card rows" },
        row(t("Platform"), null, [custom.length ? App.seg(custom.map(p => [p.id, p.name]), paste.platform, v => { paste.platform = v; App.render(); }) : "", newName, addPlatform]),
        h("div", { class: "row col" }, text, cols, preview),
        h("div", { class: "row end" },
          h("button", { type: "button", class: "btn", onclick: () => { text.value = sample; drawPaste(); } }, t("Try a sample")),
          h("button", { type: "button", class: "btn primary", onclick: run(async () => {
            if (!paste.platform) throw new Error(t("Add a platform for this OJ first"));
            if (!preview.rows || !preview.rows.length) throw new Error(t("Nothing to import: no row has a problem id"));
            const r = await Store.importPaste(paste.platform, preview.rows);
            paste.text = "";
            App.toast(t("{n} added").replace("{n}", r.added));
            App.render();
          }) }, t("Import")))));
      drawPaste();

      // plan: problems to do that have never been submitted, so the row has
      // nothing but what the platform's own catalogue says about them
      el.append(h("div", { class: "sec" }, t("Add to the plan")));
      const planText = h("textarea", { class: "area code", rows: "4", spellcheck: "false",
        placeholder: t("One problem link per line, or a platform and a problem id") }, plan.text);
      const planOut = h("div");
      planText.addEventListener("input", () => { plan.text = planText.value; });
      const drawPlan = () => {
        const res = plan.checked;
        if (!res) { planOut.replaceChildren(); return; }
        const line = (it, bad) => h("tr", null,
          h("td", { class: "muted" }, bad ? "—" : (platforms.find(p => p.id === it.platform) || {}).name || it.platform),
          h("td", { class: "pid" }, it.pid || it.line),
          h("td", null, bad ? h("span", { class: "note bad" }, t(it.why)) : (it.title || it.pid)),
          h("td", null, bad ? "" : ui.diff({ diff_level: it.diff_level, diff_raw: it.diff_raw, platform: { id: it.platform } })),
          h("td", { class: "muted" }, bad ? "" : t(it.note || "")));
        planOut.replaceChildren(h("div", { class: "card" }, h("table", { class: "tbl" },
          h("thead", null, h("tr", null, ["Platform", "Problem", "Title", "Difficulty", ""].map(c => h("th", null, t(c))))),
          h("tbody", null, res.items.map(it => line(it, false)), res.failed.map(it => line(it, true))))));
        // After adding, the line says what the add did; after a check, what a
        // add would do.
        const done = plan.done;
        planAdded.replaceChildren(done
          ? [t("{n} added to the plan").replace("{n}", done.added),
             done.already ? " · " + t("{n} already planned").replace("{n}", done.already) : ""]
          : [t("{n} to add").replace("{n}", res.items.length),
             res.failed.length ? " · " + t("{n} cannot be read").replace("{n}", res.failed.length) : ""]);
      };
      const planAdded = h("div", { class: "muted" });
      const planCheck = h("button", { type: "button", class: "btn", onclick: run(async () => {
        plan.checked = await Store.planPreview(planText.value.split(/\r?\n/));
        plan.done = null;
        drawPlan();
      }) }, t("Check the links"));
      // the plan's gaps: problems added under their id, whose own catalogue was
      // never read — the usual reason is a Luogu cookie saved after the fact
      const gapBox = h("div", { class: "row end" });
      const drawGaps = async () => {
        let n = gaps.total;
        if (!gaps.running && !gaps.done) {
          try { n = gaps.total = (await Store.planGaps()).items.length; } catch (e) { n = 0; }
        }
        if (!n && !gaps.done) { gapBox.replaceChildren(); return; }
        gapBox.replaceChildren(h("div", { class: "muted" },
          gaps.running ? t("Reading {done} of {total}…").replace("{done}", gaps.done).replace("{total}", gaps.total)
            : gaps.done ? t("{n} refreshed").replace("{n}", gaps.done) + (gaps.failed ? " · " + t("{n} failed").replace("{n}", gaps.failed) : "")
              : t("{n} problems have no title yet").replace("{n}", n)),
        gaps.note ? h("span", { class: "muted" }, " · " + gaps.note) : "",
        h("button", { type: "button", class: "btn", disabled: gaps.running || !n, onclick: run(async () => {
          // one request a problem, in order: the page is the progress bar
          const items = (await Store.planGaps()).items;
          gaps.total = items.length; gaps.done = 0; gaps.failed = 0; gaps.running = true; gaps.note = "";
          drawGaps();
          for (const g of items) {
            try {
              const r = await Store.refreshProblem(g.id);
              if (r.note) { gaps.failed++; gaps.note = r.note; } else { gaps.done++; }
            } catch (e) { gaps.failed++; gaps.note = e.message; }
            gaps.total = items.length;
            drawGaps();
            await new Promise(r => setTimeout(r, 0));
          }
          gaps.running = false;
          drawGaps();
        }) }, t("Fill them in")));
      };

      el.append(h("div", { class: "card rows" },
        h("div", { class: "row col" }, h("div", { class: "n" }, t("Problems to do")),
          h("div", { class: "d" }, t("They are listed as planned until a submission arrives, then they are whatever it says.")),
          planText, planOut),
        h("div", { class: "row end" }, planAdded, planCheck,
          h("button", { type: "button", class: "btn primary", onclick: run(async () => {
            const res = await Store.planAdd(planText.value.split(/\r?\n/));
            plan.checked = res;
            plan.done = res;
            drawPlan();
            gaps.total = 0; gaps.done = 0; gaps.failed = 0; gaps.note = "";
            drawGaps();
            App.toast(t("{n} added to the plan").replace("{n}", res.added) + (res.already ? " · " + t("{n} already planned").replace("{n}", res.already) : ""));
          }) }, t("Add to the plan"))),
        gapBox));
      drawGaps();
      if (plan.checked) drawPlan();


      // manual: one problem from its link
      el.append(h("div", { class: "sec" }, t("Add by hand")));
      const f = { platform: "", pid: "", verdict: "AC" };
      const url = h("input", { class: "field full", placeholder: "https://www.luogu.com.cn/problem/P1001", "aria-label": t("Link") });
      const title = h("input", { class: "field full", placeholder: t("Title"), "aria-label": t("Title") });
      const found = h("div", { class: "d" }, t("Paste the problem's link"));
      url.addEventListener("input", () => {
        // Go reads the link and answers the platform and the problem's id,
        // or null. An answer that comes after a later keystroke is dropped.
        const v = url.value.trim();
        const none = () => {
          Object.assign(f, { platform: "", pid: "" });
          found.textContent = v ? t("Not a link ALGOX knows") : t("Paste the problem's link");
        };
        if (!v) { none(); return; }
        Store.parseLink(v).then(m => {
          if (url.value.trim() !== v) return;
          const p = m && platforms.find(x => x.id === m.platform);
          if (!p) { none(); return; }
          Object.assign(f, { platform: m.platform, pid: m.pid });
          found.textContent = p.name + " · " + m.pid;
        }, none);
      });
      const vbox = h("span");
      const drawV = () => vbox.replaceChildren(App.seg(Store.VERDICTS.slice(0, 4).map(v => [v, v]), f.verdict, v => { f.verdict = v; drawV(); }));
      drawV();
      el.append(h("div", { class: "card rows" },
        h("div", { class: "row col" }, h("div", { class: "n" }, t("Link")), url, found),
        h("div", { class: "row col" }, h("div", { class: "n" }, t("Title")), title),
        row(t("Verdict"), null, vbox),
        h("div", { class: "row end" }, h("button", { type: "button", class: "btn primary", onclick: run(async () => {
          const id = await Store.addManual({ ...f, url: url.value.trim(), title: title.value.trim() });
          App.toast(t("Added"));
          ui.openProblem(id);
        }) }, t("Add")))));

      // the log
      el.append(h("div", { class: "sec" }, t("Import log")),
        h("div", { class: "card" }, h("table", { class: "tbl" },
          h("thead", null, h("tr", null, ["Started", "Platform", "Kind", "Fetched", "Added", "Result"].map(c => h("th", null, t(c))))),
          h("tbody", null, runs.map(r => h("tr", null,
            h("td", { class: "num" }, ui.date(r.started_at)),
            h("td", null, r.platform.name, r.handle ? h("span", { class: "muted" }, " · " + r.handle) : ""),
            h("td", { class: "muted" }, t({ sync: "Sync", paste: "Paste", manual: "Manual" }[r.kind])),
            h("td", { class: "num" }, r.fetched),
            h("td", { class: "num" }, r.added),
            h("td", null, h("span", { class: "st" }, h("span", { class: "dot " + ({ ok: "ok", running: "warn" }[r.result] || "bad") }), { ok: t("Done"), running: t("Syncing…") }[r.result] || r.error))))))));
    },
  });
})();
