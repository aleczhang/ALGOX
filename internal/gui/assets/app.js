// The page's shell: the sidebar, the header's breadcrumb and the open page.
// No framework: each page registers itself with App.page() and draws into
// the element it is given. The page talks to Go over /api/* (api.go).
(function () {
  const pages = [];
  const App = {
    state: null,
    view: "",

    // page registers a page. opts: id, title (English, through t()), group
    // (a sidebar group's English name), icon (an SVG's inner markup), foot
    // (true: at the sidebar's foot, as Settings is), render(el).
    page(opts) { pages.push(opts); },

    // api calls a JSON route; body given, it is a POST. Answers the JSON, or
    // throws with the route's own message.
    async api(path, body) {
      const init = body === undefined ? {} : { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) };
      const r = await fetch(path, init);
      if (!r.ok) throw new Error((await r.text()).trim() || r.statusText);
      return r.json();
    },

    // h makes an element: h("div", {class: "x", onclick}, child, "text").
    h(tag, attrs, ...kids) {
      const el = document.createElement(tag);
      for (const [k, v] of Object.entries(attrs || {})) {
        if (v == null || v === false) continue;
        if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
        else if (k === "html") el.innerHTML = v;
        else el.setAttribute(k, v === true ? "" : v);
      }
      for (const k of kids.flat()) if (k != null && k !== false) el.append(k instanceof Node ? k : document.createTextNode(String(k)));
      return el;
    },

    // seg is the app's segmented switch (no native <select>). An option is
    // [value, label] or [value, label, title]: a short label (a level's number,
    // which is how the app names levels) with its full name on hover.
    seg(options, value, onpick) {
      return App.h("div", { class: "seg", role: "radiogroup" }, options.map(([v, label, title]) =>
        App.h("button", { type: "button", role: "radio", "aria-checked": String(v === value), class: v === value ? "on" : null, title: title && t(title), onclick: () => v !== value && onpick(v) }, t(label))));
    },

    toast(msg) {
      const el = document.getElementById("toast");
      el.textContent = msg;
      el.hidden = false;
      clearTimeout(App._toast);
      App._toast = setTimeout(() => { el.hidden = true; }, 1800);
    },

    // link is an anchor to another site. The app's window is a WebKit view with
    // no browser in it: a link that asks for a new window has none to open in
    // (a click does nothing at all), and a plain one would replace ALGOX with
    // the site. So in the window the click goes to Go (`POST /api/open-url`) and
    // the site opens in the user's own browser; a browser opens it itself.
    link(url, label, cls) {
      const a = App.h("a", { class: cls, href: url, target: "_blank", rel: "noopener" }, label);
      if (App.state && !App.state.web) a.addEventListener("click", e => {
        if (e.metaKey || e.ctrlKey || e.shiftKey) return;
        e.preventDefault();
        App.api("/api/open-url", { url }).catch(err => App.toast(err.message));
      });
      return a;
    },

    // applyPrefs puts the theme and language of the saved settings in place.
    applyPrefs() {
      const s = App.state.settings;
      if (s.theme === "auto") delete document.documentElement.dataset.theme;
      else document.documentElement.dataset.theme = s.theme;
      setLang(s.lang);
    },

    show(id) {
      const p = pages.find(x => x.id === id) || pages[0];
      App.view = p.id;
      // A page that keeps state across redraws starts fresh when opened.
      if (App.onShow && App.onShow[p.id]) App.onShow[p.id]();
      try { localStorage.setItem("algox.lastView", p.id); } catch (_) { }
      if (location.hash !== "#/" + p.id) history.replaceState(null, "", "#/" + p.id);
      App.render();
    },

    render() {
      renderNav();
      const p = pages.find(x => x.id === App.view);
      document.getElementById("crumb").replaceChildren(App.h("span", null, t(p.title)));
      document.title = "ALGOX · " + t(p.title);
      const el = document.getElementById("page");
      el.replaceChildren();
      // A page whose data can't be fetched says why instead of staying blank.
      Promise.resolve(p.render(el)).catch(e => {
        if (App.view !== p.id) return;
        // With no database the banner already says why; don't say it twice.
        const note = App.state.dataProblem && App.ui ? App.ui.dataNote()
          : App.h("div", { class: "banner" }, App.h("span", { class: "dot bad" }), t("This page couldn't load: {e}").replace("{e}", e.message));
        el.replaceChildren(note);
      });
    },

    async start() {
      document.body.classList.toggle("mac", /Mac/.test(navigator.platform));
      App.state = await App.api("/api/state");
      document.body.classList.toggle("web", App.state.web);
      document.body.classList.toggle("window", !App.state.web);
      if (!App.state.web) loadRuntime();
      App.applyPrefs();
      window.addEventListener("hashchange", () => App.show(location.hash.slice(2)));
      let first = location.hash.slice(2);
      if (!first) try { first = localStorage.getItem("algox.lastView") || ""; } catch (_) { }
      App.show(first);
    },
  };

  // loadRuntime brings in Wails' own script, the only reader of
  // --wails-draggable: it starts the window drag from the bars that declare
  // one, and turns a double-click there into the window's zoom. Without it
  // those bars are drawn but inert. Only the window loads it: a browser has
  // no window to drag and no /wails/runtime.js to load.
  function loadRuntime() {
    const s = document.createElement("script");
    s.type = "module";
    s.src = "/wails/runtime.js";
    s.onerror = () => console.error("algox: the Wails runtime did not load, so the bars cannot drag the window");
    document.head.append(s);
  }

  function navButton(p) {
    return App.h("button", {
      type: "button", class: "nav-i" + (p.id === App.view ? " on" : ""), "aria-current": p.id === App.view ? "page" : null,
      onclick: () => App.show(p.id),
    }, App.h("i", { class: "nav-ic", "aria-hidden": "true", html: '<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">' + (p.icon || "") + "</svg>" }),
      App.h("span", null, t(p.title)));
  }

  function renderNav() {
    const nav = document.getElementById("nav");
    const kids = [];
    let group = null;
    for (const p of pages.filter(x => !x.foot)) {
      if (p.group && p.group !== group) kids.push(App.h("div", { class: "nav-gl" }, t(p.group)));
      group = p.group;
      kids.push(navButton(p));
    }
    nav.replaceChildren(...kids);
    document.getElementById("navFoot").replaceChildren(...pages.filter(x => x.foot).map(navButton));
  }

  window.App = App;
})();
