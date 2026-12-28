# Startup dashboard

## Summary

Sunny opens on a centered dashboard inspired by terminal editor start screens. Choose Files, History, Receive, Update (when available) or Quit using the keyboard or mouse. The dashboard shows a gradient SUNNY wordmark, LAN address, saved transfer count and a version label pinned to the last terminal row. Users can still open Files directly.

## Files changed

| File | Reason |
| --- | --- |
| `internal/ui/dashboard.go` | Implements the dashboard state, menu actions, layout, mouse hit testing, info refresh and animation. |
| `internal/ui/logo.go` | Stores the large and compact logo strings and their adaptive foreground palette. |
| `internal/ui/icons.go` | Adds Update and Quit glyphs to the existing icon definitions. |
| `internal/ui/router.go` | Resolves the root screen and nested views, and shares the History entry action. |
| `internal/ui/ui.go` | Connects startup, Esc navigation and Bubble Tea messages to the router and dashboard. |
| `internal/ui/update.go` | Announces updates on the dashboard and reuses the existing update flow when selected. |
| `internal/ui/preview.go` | Uses the active screen to manage preview loading, and documents Esc in browser help. |
| `internal/preview/config.go` | Adds startup, dashboard icon and animation preferences to the existing JSON config. |
| `cmd/sunny/main.go` | Supports `--files` and the `files` subcommand while preserving preview flags. |
| `internal/update/update.go` | Defaults the existing linker-controlled version variable to `dev`. |
| `internal/ui/dashboard_test.go` | Tests responsive layout, ANSI background safety, version placement, navigation, mouse clicks and dashboard settings. |
| `internal/ui/ui_test.go` | Starts existing browser-focused tests explicitly in Files mode. |
| `internal/ui/preview_test.go` | Uses Files startup for preview tests and checks invalidation when returning to the dashboard. |
| `internal/ui/receive_test.go` | Keeps existing receive and send flow tests starting in Files mode. |
| `internal/ui/layout_test.go` | Keeps existing transfer and screen background regression tests starting in Files mode. |
| `internal/preview/config_test.go` | Tests default configuration, partial JSON and validation of startup preferences. |
| `cmd/sunny/main_test.go` | Tests startup config and CLI overrides. |
| `README.md` | Explains the dashboard, shortcuts, configuration and usage, with a screenshot placeholder. |
| `HOW_IT_WORKS.md` | Documents the screen router, dashboard layout and version source. |
| `CHANGELOG.md` | Lists the dashboard under the Unreleased Added section. |
| `.gitignore` | Makes the dashboard implementation notes and updated architecture document trackable. |

## What changed step by step

1. Add a new dashboard state to the main model. It remembers the selected menu row, LAN IP, transfer count and the short logo animation.
2. Keep the existing screen state for sending, receiving and History. Add a small router so the main view knows which screen to draw.
3. Make Dashboard the usual first screen. Add a config preference and CLI flags to choose Files instead.
4. Put the two logo strings in their own file and apply the theme's foreground colors one row at a time. Allow a short highlight animation on first appearance.
5. Build a menu with shortcuts in a fixed-width column. The selected row has a marker and a bold accent label. Calculate mouse hit areas using the rendered block's placement.
6. Join the logo, tagline, menu and status with Lip Gloss, then place the full block within the space above the final terminal row. Put the version on the final row so it stays visible when the terminal shrinks.
7. Get the LAN IP and saved history count using a Bubble Tea command. Refresh this data each time the dashboard opens.
8. Reuse the update checker. When an update exists, add its menu row and version notice. Selecting Update starts the existing download and verification flow.
9. Add regression tests for dashboard sizes, status, color output, routing, preferences and CLI options. Update existing screen tests to start in Files explicitly.

## Key code explained

The root model keeps either Dashboard or Files as its root. The `currentScreen()` method chooses the visible screen from the active transfer, History, Receive, help or update state. When an existing view closes at its top level, the router returns to the dashboard.

The `dashboardLayout()` method determines which logo size fits, builds a list of menu rows, and joins the parts with `lipgloss.JoinVertical(lipgloss.Center, ...)`. It also records the visible menu rectangle so mouse clicks activate the correct row. The `dashboardView()` method uses the main terminal area and final row separately.

```go
main := lipgloss.Place(width, height-1, lipgloss.Center, lipgloss.Center, block)
version := lipgloss.PlaceHorizontal(width, lipgloss.Center, versionLine)
return main + "\n" + version
```

The dashboard reads `update.Version`, the same variable used by the command-line version output and updater. Release builds inject it with linker flags. An ordinary local build displays `dev`.

## Problems and fixes

- The initial browser-focused tests assumed the application opened Files. They now explicitly select Files startup, allowing the same tests to verify the original workflows.
- A release arriving while the dashboard is open used to cause the shared update popup to take precedence. The dashboard now announces that update through its menu and version row, and the existing popup opens when the user activates Update.
- Terminal previews can leave graphics behind when a view changes. The preview pipeline now checks the active route, so visiting the dashboard invalidates an existing preview and uses the established clearing behavior.
- Small screen sizes can push a version line off the screen. The version row is reserved before laying out the menu, and the logo is omitted as space becomes limited. Very short windows show the currently selected portion of the menu.

## How to test

From the repository root, run:

```sh
go vet ./...
go test ./...
CGO_ENABLED=0 go build ./...
CGO_ENABLED=0 go build -o sunny ./cmd/sunny
./sunny
```

- Open the default dashboard at 120×40, 80×24 and 50×15. Check the logo size, menu alignment, info line and bottom version.
- Use **j/k**, arrow keys and Enter. Click each menu row and try **f**, **h**, **r**, **?** and **q**.
- From Files, History and Receive, press Esc to return to the dashboard. In a nested filter, history detail, folder picker or cancellation confirmation, Esc closes that view first.
- Run `sunny --files` or `sunny files` to skip the dashboard. Try `"start_screen": "files"` in config.json too.
- Set `"icons": false` and `"animations": false` in config.json. Check the plain markers and static logo.
- To test a release version label without creating a Git tag, use a local build with the existing linker flag, for example:

```sh
CGO_ENABLED=0 go build -ldflags "-X sunny/internal/update.Version=v0.4.0" -o /tmp/sunny-versioned ./cmd/sunny
/tmp/sunny-versioned --version
```

The automated tests simulate an available update so no release download or installation is needed.

## Limitations and ideas

- The transfer count represents the retained local history, which is limited to the most recent 200 records. LAN details are refreshed on entering the dashboard. If the IP or history cannot be read, the footer shows an unavailable value.
- The icons and animations settings control the dashboard. Existing file browser icons and transfer animations keep their established behavior.
- In extremely narrow terminals, labels, footer and update messages may be shortened. At one row only the version is visible. Other screens retain their existing minimum terminal size.
- Local `dev` builds do not automatically check for release updates because the updater compares stable version numbers. Release builds continue to use the linker-provided version.
- The automated tests inspect rendered terminal text and ANSI escapes. Actual font glyph appearance, mouse behavior in terminal multiplexers and the QR/device workflows can also be checked manually.
- Future ideas include a recent-transfers list and a configurable tagline, if desired.
