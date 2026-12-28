# UI background rendering fix

## Summary

The Send, Receive and Done views now render as centered blocks on the terminal's own background. The QR code keeps its black modules and white quiet zone within its own rectangle. History selection, help, browser panels and the update modal also use the terminal background. Transfer state, selection, keybindings and networking are unaffected.

## Files changed

| File | Reason |
| --- | --- |
| `internal/ui/ui.go` | Remove the screen-wide background, adapt text colors, and retain the gradient progress bar. |
| `internal/ui/layout.go` | Join centered content at its natural width and place it once in the terminal. |
| `internal/ui/receive.go` | Use the shared layout for receive screens and include wrapped lines in QR fit checks. |
| `internal/ui/history.go` | Remove the selected-row background and center the empty and confirmation messages. |
| `internal/ui/preview.go` | Center the help block while preserving the alignment of the keyboard shortcut columns. |
| `internal/ui/update.go` | Center update modal content and omit the border on narrow terminals. |
| `internal/qr/qr.go` | Use black modules and white paper with terminal color-profile fallbacks. |
| `internal/ui/layout_test.go` | Check screen geometry, background escape sequences, QR quiet zones and the completed progress bar. |
| `go.mod` | Declare the existing termenv dependency as direct for QR color-profile selection. |
| `.gitignore` | Allow this change note to be tracked in the otherwise locally ignored docs directory. |
| `CHANGELOG.md` | Record the fix under Fixed. |

## Root cause

The previous screen-wide Lip Gloss style applied a background color to content that was already padded and positioned. Styled text, embedded ANSI resets (such as those within the QR code), and unstyled terminal padding could therefore produce different backgrounds across a single row. Full-width alignment also made the layout dependent on padding at several levels.

## Implementation

1. Remove the outer screen background and foreground wrapper. Plain text inherits the terminal defaults, while existing semantic foreground colors use the original dark palette and higher-contrast light variants.
2. Join the transfer and receive lines with `lipgloss.JoinVertical(lipgloss.Center, ...)` at their natural width. Wrap oversized text and place the resulting block once using `lipgloss.Place`. Keep the receive upload list top-aligned for stable scrolling.
3. Keep the progress bar's blue-to-green gradient, fixed total width, subtle empty track and fully filled Done state. Resize the bar with the terminal.
4. Render QR rows with explicit black foreground and white background, using truecolor, 256-color or basic ANSI sequences. Preserve the four-module quiet zone from the QR encoder (four columns and two terminal rows on each side) and reset the colors before emitting any surrounding spacing.
5. Remove background highlighting from history rows while retaining the selection marker and bold accent. Keep the help shortcuts in aligned columns and existing rounded panel borders at regular widths. Omit borders in narrow browser, history and update views while preserving the list interior.
6. Add rendering assertions for 80×24, 120×40 and 55×24 screens in dark and light palettes, including truecolor, 256-color and basic ANSI.

## How to test

Run from the repository root.

```sh
go vet ./...
go test ./...
go build ./...
go build -o sunny ./cmd/sunny
```

In Kitty, Konsole and xterm, repeat the following with dark and light terminal themes.

- Open Sunny, mark a file with Space and press `s`. Check that the status, URL, QR and hint share a center and the surrounding area uses the terminal background.
- Scan the QR code with a phone on the same network and complete the download. Check that the progress bar remains centered at the same width as it fills. Done should display a completely filled bar, speed, selection toggle and exit hints.
- Resize to 120×40, 80×24 and around 55×24. Verify readable wrapped text and the URL fallback when the QR cannot fit.
- Open Receive with `r`, History with `h`, and Help with `?`. Inspect the folder picker, receive QR, cancellation confirmation, history selection and any available update prompt.

## Limitations

- The original minimum terminal size of 50 columns by 15 rows still applies. Extremely short windows use the existing resize or QR fallback message.
- Basic ANSI terminals can customize their black and bright white palette entries. Absolute black and white are used when the reported profile supports truecolor or 256 colors.
- Terminal font glyph shapes and theme detection depend on the emulator. Automated tests exercise ANSI output and geometry but do not replace manual QR scanning and visual inspection in each named emulator.
- Image previews retain their own pixel colors, including the background needed for half-block images. Browser and history navigation remain list-based.
