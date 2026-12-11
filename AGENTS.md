# AGENTS.md

## 本地临时文件

- Windows 构建产物、探针、截图、监控日志和一次性 `.ps1` 脚本统一放在 `D:\tmp` 下（例如 `D:\tmp\LiteBuild`、`D:\tmp\LiteProbe`、`D:\tmp\ps1`），不要写到 `D:\` 根目录。`D:\Lite` 是安装目录，保持原位。

## Tests

Only write a test for behaviour that can actually break. If the code under test could change without the test noticing, or the test would fail on a harmless rewording, don't write it.

**Write tests for:**

- What input does: clicks, keys, drags, gestures and scrolling, and the state or effect they lead to (seeking when the progress bar is let go, Space after opening Now Playing, back and forward, flinging the cover, liking a song, leaving a station, switching source).
- Logic that doesn't need a view: parsing lyrics, formatting times and counts, the player's queue, seeking, fading and cache, decoding streams and images.
- A regression you just fixed. Say in the test's comment what went wrong.
- Frame budgets, in `perf_test.go`, so idle views don't start asking for frames they don't need.

**Don't write tests that:**

- Check that a list of labels shows on screen. That repeats the view code and breaks whenever the wording changes.
- Check default settings or the order of rows in a form.
- Test MyGo itself, for example that `AnimateTo` or a spring moves from 0 to 1.
- Depend on the wall clock. `ui.NewTester` starts its clock at the current time, so anything with a phase taken from the clock passes or fails depending on when the test runs. Also, `FramePending` ignores frames waiting on `After` or `Painter.After`.

**How:**

- Build views with `ui.NewTester` and set up the app with `newTestApp` (in `internal/app/helpers_test.go`). Find elements by their accessibility label, then `Click`, `RightClick`, `Press`/`Move`/`Release` or `Key`, and check the app's state afterwards.
- Swap out sources with `fakeSource` (in `internal/app/helpers_test.go`), setting the methods the test needs and deleting from `caps` what it should hide. Swap the clipboard and dialogs through package variables such as `copyText` and `pickFolders`, and restore the real one with `defer`.
- See what comes back from a source's goroutine with `posts` and `runPost`.
- Look at visuals instead of asserting on them. The `MM_FRAMES` tests save PNGs into that directory and skip when it isn't set. Check pixels only for coverage, such as whether a layer still covers the window.
- Start each test with a one-sentence comment saying the behaviour it checks, in the style of the code.
- Run `go test ./internal/...` before committing, and run a new UI test with `-count=5`. Fix or delete a flaky test; don't retry it.

## UI & Product Review

- Design for compact desktop viewports (Settings is `780x640`, minimum `640x420`). Do not add top/bottom status banners, "everything is OK" notices, redundant explanation boxes, or manual maintenance buttons when automatic and silent-when-healthy UX works.
- Put validation and error feedback where the user is looking: use high-contrast accent styling (`p.accent`) in a pre-allocated in-place slot (no scroll-jump) plus a viewport-anchored themed toast (`appToastViewport`) so errors remain visible at any scroll position without crossing the sidebar hairline or covering the player bar.
- Before installing, committing, or shipping any user-facing UI change, follow the `product-manager-review` skill: define and consult a dedicated `product-manager` subagent for UX critique and obtain its visual sign-off on `MM_FRAMES` rendered screenshots (including minimum viewport and error states).

## Releases & Versioning

- Follow `RELEASING.md` as the single source of truth for Semantic Versioning, Go/No-Go release gates, platform verification tiers, and rollback/hotfix rules. Never skip version numbers arbitrarily or rewrite published tags.
- Before cutting a release or deciding a version number, follow the `project-manager-release` skill to run a `project-manager` subagent Go/No-Go audit against `CHANGELOG.md`, `mygo.config.ts`, `.github/workflows/release.yml`, GitHub Secrets/tags, and verified platform scope.
