# Vendored dependencies

`go-webview2` is a security-patched copy of
`github.com/jchv/go-webview2@v0.0.0-20260205173254-56598839c808` (MIT, see
`go-webview2/LICENSE`). The patch is intentionally small and local:

- all permission requests are denied (no ClipboardRead; `SetPermission` removed);
- `NavigationStarting` allows only the initial `data:text/html;charset=utf-8;base64,`
  document (WebView2 `NavigateToString`), `about:blank` and `about:srcdoc`;
  http/https/file/javascript and other data URLs are cancelled;
- `NewWindowRequested` marks every new window handled (no popups);
- the JS–Go bridge accepts messages only from the exact
  `data:text/html;charset=utf-8;base64,` document or `about:blank`; plain data,
  `about:srcdoc`, http/https/file/javascript sources are rejected
  (`bridge_guard_windows_test.go`, run on Windows in the gate);
- the controller's `AllowExternalDrop` is turned off when the runtime provides
  `ICoreWebView2Controller4`.

This is the P0.3 fix from `docs/SECURITY-SCAN-REVIEW-2026-12-23.md`. Do not
replace with upstream blindly: the stock library allows ClipboardRead and does
not expose native navigation blocking. Build is still `CGO_ENABLED=0`; the
module is pure Go and winloader is fetched as before.
