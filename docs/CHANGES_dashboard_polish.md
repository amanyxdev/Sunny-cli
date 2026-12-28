# Dashboard polish

## Summary

The Sunny dashboard has more breathing room, a hand-drawn warm gradient sun above the large wordmark, and a brighter version label with an empty row beneath it. The menu remains compact on shorter terminals. The existing keyboard, mouse and navigation actions are preserved.

## Files changed

| File | Reason |
| --- | --- |
| `internal/ui/dashboard.go` | Adds responsive blank rows, shared menu-row spacing for clicks, and bottom padding for the version. |
| `internal/ui/logo.go` | Adds the hand-drawn sun and its adaptive yellow-to-orange palette. |
| `internal/ui/dashboard_test.go` | Verifies spacing, sun visibility, version placement, and mouse clicks at different terminal sizes. |
| `internal/update/update.go` | Resolves the version from linker flags, Go build information or the development fallback. |
| `internal/update/update_test.go` | Tests version precedence, clean tag prefixes and development builds. |
| `Makefile` | Builds Sunny with the version from Git metadata. |
| `.goreleaser.yml` | Uses the shared linker variable and the existing release binary and checksum names. |
| `README.md` | Describes the polished dashboard and version-aware build command. |
| `HOW_IT_WORKS.md` | Explains the revised layout and version resolution. |
| `CHANGELOG.md` | Records the polish and version resolution under Changed. |
| `.gitignore` | Allows this implementation note to be tracked. |

## What changed step by step

1. Reserve two bottom rows when the terminal has room. Draw the version in the first of those rows and leave the second empty. Use the brighter theme text color for the version.
2. Calculate the menu height before building the rest of the dashboard. At 30 rows or taller, leave one blank row after each menu item except the last. Shorter terminals continue to use consecutive rows.
3. Put a blank row between the logo and tagline and another between the menu and information line when room permits.
4. Draw the sun using block characters and rays. Apply a yellow-to-orange foreground gradient. Show it with the large logo at 80 columns and 32 rows or larger.
5. Join the complete main dashboard block with Lip Gloss and center it once. Use the remaining bottom space for the version.
6. Adjust mouse hit testing to use the same menu-row spacing that the view uses. Blank rows between items do not activate anything.
7. Resolve the existing version variable once when Sunny starts. Use a linker-injected version first, a valid Go module version next, and `dev` otherwise. Add a leading `v` to a clean version if needed.
8. Add `make build` and the GoReleaser configuration. Both inject `sunny/internal/update.Version`, the same variable used by the existing release workflow.
9. Extend the dashboard rendering and version-resolution tests.

## Key code explained

The dashboard layout stores the distance between menu items as `menuStride`. It is one row in short terminals and two rows in tall terminals. When a mouse click occurs, dividing its row offset by the stride selects the corresponding item. A click on a leftover row in a two-row interval is a click on the blank space.

The layout reserves space before centering the main block, so extra decoration cannot push the version off-screen. The sun disappears before the large logo is replaced by the compact wordmark.

The version variable is resolved during package initialization using `runtime/debug.ReadBuildInfo()` only when the linker did not provide a value. The updater continues to use the shared version and only accepts clean, stable versions for release checks.

The Makefile passes `git describe --tags --always --dirty` through Go's `-ldflags -X` option. GoReleaser's build configuration uses its version template and the same variable, with standalone binaries and per-binary SHA-256 checksum files. The existing GitHub Actions release workflow already uses that linker variable. [GoReleaser Go builds](https://goreleaser.com/customization/builds/builders/go/), [binary archives](https://goreleaser.com/customization/package/archives/), [checksums](https://goreleaser.com/customization/package/checksum/).

## Problems and fixes

- Adding blank rows between menu entries changes their screen coordinates. The renderer and mouse handler now share the row spacing, so clicking an actual item still selects the intended action.
- Adding art and padding consumes terminal rows. The layout reserves menu, info and version space before adding optional decoration, and omits the extra bottom padding in extremely short terminals.
- A default version string of `dev` prevented distinguishing a linker override from an unversioned build. The linker variable starts empty and is resolved once using the build metadata fallback.
- The existing updater requires stable tags with a leading `v`. Clean versions are normalized while Git commit descriptions and dirty suffixes are preserved.

## How to test

Run from the repository root.

```sh
go vet ./...
go test ./...
CGO_ENABLED=0 go build ./...
make build
./sunny --version
./sunny
```

- Open a 120×40 terminal and check that the sun is centered above the logo, the menu entries have blank rows between them, and the version is centered above the empty bottom row.
- Resize to 80×32, 80×30, 80×24 and 50×15. The sun should disappear below 32 rows, the menu should become tight below 30 rows, and the compact wordmark should appear when the large logo no longer fits.
- Click each menu item in the tall layout, including a click in the blank space between items. The blank space should have no action. Keyboard navigation continues to work.
- Set `"animations": false` in config.json to disable the existing logo shimmer. The new sun is static.
- Compare the Git-described version from `make build` with an ordinary local build and a build with an injected version.

```sh
git describe --tags --always --dirty
CGO_ENABLED=0 go build -o /tmp/sunny-module ./cmd/sunny
/tmp/sunny-module --version
CGO_ENABLED=0 go build -buildvcs=false -o /tmp/sunny-dev ./cmd/sunny
/tmp/sunny-dev --version
CGO_ENABLED=0 go build -ldflags "-X sunny/internal/update.Version=0.4.1" -o /tmp/sunny-versioned ./cmd/sunny
/tmp/sunny-versioned --version
```

With GoReleaser installed, `goreleaser check` can validate the release configuration without publishing a release.

## Limitations and ideas

- The sun is static. The existing config-controlled, first-appearance logo shimmer still runs when enabled. A subtle ray twinkle could be added in the future.
- At very small terminal sizes, the dashboard drops optional spacing to keep the version and visible menu usable. The last physical row becomes the version when there is no space for bottom padding.
- Git descriptions containing a commit hash or dirty suffix are kept as-is. Go 1.24 can also derive a module version from a Git checkout, such as a version ending in `+dirty`. These development versions are displayed but remain ineligible for the stable release updater.
- The rendering tests exercise ANSI output, dark and light palettes, and terminal geometry. Actual font shapes can vary between terminal emulators.
