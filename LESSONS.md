# Lessons

What merged work got wrong, and the rule that would have caught it. Newest
first. Each entry: the date, what happened (with the commit or issue), and
the rule.

<!-- Example:
## 2025-01-01: a setting saved from the browser bypassed its check
`POST /api/settings` wrote the body without `Settings.Check` (abc1234).
Rule: every write route checks through the package that owns the file.
-->

## 2026-11-26: the Mac app's top bars dragged nothing and a double-click did not zoom
The bars carried `--wails-draggable: drag`, but the page never loaded
`/wails/runtime.js`, and that script is the only thing that reads the
property: it sends `wails:drag` and `wails:drag:doubleclick`, which Wails
needs to start the drag and to zoom. So the bars were drawn and inert. It
looked right in a browser, where there is no window to drag at all.
Rule: a CSS property that Wails acts on is a request, not a behaviour; check
that the script which carries the request out is loaded, and check the app's
own window, not only a browser.

## 2026-11-26: the detail page's "Open on Luogu" did nothing in the Mac app
The link was `<a target="_blank">`. A WKWebView has no window to open one in:
Wails implements `runOpenPanel` and the camera prompt but not
`createWebViewWithConfiguration`, so the click was cancelled silently. The
same link in a browser worked, which is why it shipped.
Rule: a link to another site goes through `App.link()`, which asks Go
(`POST /api/open-url`) in the window. Check a page's links in the app's own
window, not only in a browser.

## 2026-11-25: the Mac app showed the prohibited icon
The bundle was created on Windows, so `CFBundleExecutable` stayed `algox.exe` while `Contents/MacOS` held `algox`. macOS treats that as a broken app and draws the circle-slash, ignoring `icons.icns`.
Rule: after the first `wails3 task common:update:build-assets`, `CFBundleExecutable` must equal `APP_NAME` with no `.exe`.

## 2026-11-25: a double-click on the window top did not zoom
`InvisibleTitleBarHeight` made the top strip start a native drag on the first
click, so the second click never reached Wails' zoom. The logo sat 84px from
the left, inside the traffic lights on a Mac with the larger title-bar buttons.
Rule: the page's header is the drag region (`--wails-draggable`); do not add
a native invisible title-bar strip beside it. Keep the brand at the same inset
as magpie (96px, level with the lights).
