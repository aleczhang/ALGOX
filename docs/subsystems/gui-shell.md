# GUI app shell

ALGOX shows one web page in two places: the desktop app's window (Wails v3)
and a browser. Both are served by the same `Handler` from embedded assets;
the page talks to Go over a JSON API, with no bindings and no bundler.

## Responsibilities and sources of truth

| Part | Responsibility | Source |
| --- | --- | --- |
| Commands | `algox` / `algox app` runs `gui.Run`; `algox web [--host] [--port]` runs `gui.ServeWeb`. A `-tags nogui` build has no desktop app and says so. | [`main.go`](../../internal/cli/main.go), [`app_off.go`](../../internal/gui/app_off.go) |
| Desktop app | `Run` makes one window that loads `/` from a `Handler` with `Web` false, in-process (no port, no key). It starts Browser access (`AppPage.Start`) and stops it on shutdown. | [`app.go`](../../internal/gui/app.go) |
| API and assets | `NewHandler` serves `assets/` and `GET /api/state`, `POST /api/settings`. `GET/POST /api/web-page` exist only on the window's handler, so a browser can't read the key or turn its own access off. `POST /api/open-url` is on the window's handler too: it hands an http/https address to `Handler.OpenURL`, which `Run` sets to Wails' browser (`app.Browser.OpenURL`). | [`api.go`](../../internal/gui/api.go) |
| Data routes | `GET /api/platforms`, `/api/problems` (`q`, `platform`, `status`, `pending=1`), `/api/problems/{id}`, `/api/overview` (with `dueCount`), `/api/accounts`, `/api/imports`, `/api/review`, `/api/stats`; `POST /api/platforms`, `/api/problems/{id}/review`, `/api/review/{id}/grade`, `/api/accounts` (a Codeforces handle is checked with `user.info` and stored as CF writes it, an AtCoder one with `atcoder.jp/users/<handle>`, a Luogu uid with its practice page, which needs the saved cookie), `/api/accounts/{id}/sync` (starts a Codeforces, AtCoder or Luogu sync in the background through the shared `Syncer`, one per account at a time, 409 while one runs; the Import page re-reads every 2 s while a run is `running`), `/api/import/paste`, `/api/import/manual`. On the window's handler and a browser's alike; each calls `internal/store`. A missing id is 404, a bad body or value 400. `Run` and `ServeWeb` open `algox.db` once (`OpenData`) and share it; when it can't be opened the app still starts, every data route answers 503 with the reason, `/api/state` carries it as `dataProblem`, the pages show it in one banner, and Settings keeps working. | [`data.go`](../../internal/gui/data.go) |
| Browser access | Settings › Browser access picks Off, This computer (`127.0.0.1`) or Local network (every address) and a port (1024–65535). Mode, port and key are kept in `web-page.json` (0600, beside `settings.json`, never in it). The key is made the first time it's turned on and kept across restarts; New key replaces it and signs every browser out (`webGuard.SetKey`). A file that can't be read leaves it off and says why; a taken port is shown as the problem. Quitting the app stops it. | [`apppage.go`](../../internal/gui/apppage.go) |
| Sign-in | `webGuard`: the link's `?k=` sets an HttpOnly, SameSite=Lax cookie (a hash of the key) and redirects without the key; later requests need the cookie. Cross-origin writes are refused (`http.CrossOriginProtection`), and any request whose `Sec-Fetch-Site` is `cross-site` or `same-site`. | [`guard.go`](../../internal/gui/guard.go) |
| `algox web` | The same page and guard with no desktop app; a key per run, or `ALGOX_WEB_KEY`. Defaults to `127.0.0.1:18420`. | [`web.go`](../../internal/gui/web.go) |
| The page's data | `store.js` is the pages' only way to the data: each method calls a data route. It keeps the kinds the schema allows (verdicts, statuses, causes, levels) as `t()` keys, and still reads pasted tables and problem links itself. A page whose render fails shows why instead of staying blank. Codeforces, AtCoder and Luogu sync. The Luogu row also takes a session cookie: `GET/POST/DELETE /api/luogu/cookie` checks it against Luogu and keeps `_uid` and `__client_id` in `luogu-cookie.json` (0600); these routes work with no database. | [`store.js`](../../internal/gui/assets/store.js), [`app.js`](../../internal/gui/assets/app.js) |
| Stats page | `#/stats` draws `GET /api/stats`: the twelve-week calendar, problems by platform, pass rate by level, results and causes. The sidebar order is the script order in `index.html`. | [`pages/stats.js`](../../internal/gui/assets/pages/stats.js) |
| Review queue | `#/review` walks today's queue one problem at a time: the problem, its causes and notes from `review`, its link, and 忘了 / 勉强 / 记得 (`POST /api/review/{id}/grade`); the page keeps its place across redraws and starts a new queue when opened again (`App.onShow`). The Overview's first card is `dueCount` and opens it. | [`pages/review.js`](../../internal/gui/assets/pages/review.js), [`pages/overview.js`](../../internal/gui/assets/pages/overview.js) |
| The page | `app.js` is the shell: the sidebar (pages in groups, Settings at the foot), the breadcrumb header, and the open page. Pages register with `App.page({id, title, group, icon, foot, render})`. The open page is in the hash (`#/settings`) and in localStorage `algox.lastView`. `body.web` / `body.window` and `body.mac` mark where it runs. A link to another site is made with `App.link()`: a browser opens it itself, while in the window the click goes to `POST /api/open-url`, because a WebKit view has no window a `target=_blank` link could open in (the click does nothing) and no address bar to come back from. Strings go through `t()` (`i18n.js`, zh and en). Under 640px the sidebar becomes a bar on top. | [`app.js`](../../internal/gui/assets/app.js), [`app.css`](../../internal/gui/assets/app.css), [`pages/`](../../internal/gui/assets/pages) |
| Window chrome | On a Mac the title bar is hidden and the traffic lights sit in the sidebar (`macWindow`, `MacTitleBarHiddenInset`). There is no invisible title-bar strip: that strip drags on the first click, so a double-click never zooms. The sidebar's top and the header are the drag region (`--wails-draggable`); Wails zooms on a double-click there, and a control in them stays a click. The logo and name sit 96px in from the left, level with the lights. The page scrolls in `.page` with an 8px thumb, and once the window is wider than about 1200px the column centres instead of sitting against the sidebar. | [`app.go`](../../internal/gui/app.go) `macWindow`, [`app.css`](../../internal/gui/assets/app.css) |
| Settings | `settings.json`: theme (auto/light/dark), language (auto/zh/en). `Check` refuses other values; a refused save writes nothing. | [`settings.go`](../../internal/settings/settings.go) |

## Runtime path

1. `algox` → `cli.Main` → `gui.Run`: builds the browser `Handler`, wraps it in `AppPage`, builds the window's `Handler`, starts Wails.
2. The page loads `/api/state` and draws the sidebar and the page the hash or `algox.lastView` names (else the first).
3. A setting is saved with `POST /api/settings`, which answers the new state.
4. Browser access is applied with `POST /api/web-page`, which saves the file, then restarts the listener (mode or port changed) or swaps the key.
5. A link to an OJ is clicked: in the window `App.link` posts the address to `/api/open-url` and Go opens it in the user's browser; in a browser the anchor opens itself.

## Verification

`go test ./...`: `TestGuardLetsInOnlyWithTheKey`,
`TestWebPageRoutesAreOnTheWindowOnly`, `TestOpenURLRouteOpensInTheUserBrowser`,
`TestAppPageServesWithItsKeyAndTurnsOff`,
`TestAppPageTurnsDownBadChoices`, `TestAppPageUnreadFileServesNothing`,
`TestSaveLoadAndRefuse`, `TestDataRoutes`, `TestNoDatabaseLeavesSettingsWorking`, `TestSyncRoute`, `TestLuoguCookieRoute`,
`TestReviewRoutes`, `TestStatsRoute`.
