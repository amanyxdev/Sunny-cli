# Changelog

## Unreleased

### Added

- Startup dashboard with a responsive gradient logo, keyboard and mouse shortcuts, LAN and transfer summary, and pinned release version.
- Dashboard startup, icon and animation settings, plus `--files` and `files` shortcuts to open the browser directly.

### Changed

- Version resolution prefers a linker-injected version, then valid Go module metadata, with `dev` as the fallback. The Makefile and GoReleaser use the same version variable as the release workflow.
- Esc returns from the Files, History and Receive screens to the dashboard after closing any nested views or confirmations.
- Polished dashboard spacing and version contrast, added a warm gradient sun above the large logo, and reserved a blank bottom row.

## 0.4.0

### Added

- Resizable, toggleable file preview pane with metadata, text, directory, ZIP, TAR and TAR.GZ previews.
- Kitty, iTerm2, Sixel and truecolor or 256-color half-block image rendering for JPEG, PNG, GIF, WebP and BMP.
- Automatic terminal detection, preview config and CLI overrides, and backend diagnostics.
- Debounced background loading, stale-result rejection, a 50-entry LRU and preview scrolling.
- Preview selection totals, security limits, regression tests and documentation.

### Changed

- Browser defaults to a 60/40 split and expands the file list when the preview is hidden.
- Help opens as a dedicated view.
- Source builds report v0.4.0 and release linker flags remain supported.

### Fixed

- Preview content and browser filenames are sanitized before terminal rendering.
- Image graphics are cleared when the cursor, view or pane size changes, and on exit.
- Removed trailing terminal background strips, centered transfer content and QR codes, and kept progress bars and text readable across terminal themes and sizes.
