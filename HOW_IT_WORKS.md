# How Sunny works

Sunny is a Go terminal file-sharing application. Bubble Tea manages messages, commands and application state. Lip Gloss draws the dashboard, browser, send and receive screens, and history using the existing Catppuccin-inspired palette. The server exposes transfers over the local network and QR codes point phones to the relevant endpoint.

## Screen router and startup dashboard

The root Bubble Tea model in `internal/ui/ui.go` stores the current root screen, Dashboard or Files. The small router in `internal/ui/router.go` resolves the active view from that root and the existing history, receive, transfer, help and update states. Visiting the dashboard stops file preview work because the preview pipeline checks the active screen.

The dashboard starts by default. The configuration field `start_screen` or the CLI options `--files` and `files` can open Files directly. The dashboard owns its menu selection and handles its own keyboard and mouse events in `internal/ui/dashboard.go`. Menu actions call the existing navigation and updater functions. Escape exits the Files or History list or Receive mode to the dashboard, while nested filters, details, folder pickers and cancellation confirmations retain their usual priority.

The logo in `internal/ui/logo.go` is a constant made of text glyphs. Lip Gloss applies one adaptive foreground color per row. Terminals at least 80 columns wide and 28 rows tall show the large logo. The warm gradient sun appears above the large logo at 32 rows or taller. Smaller windows hide the sun first, then use a compact wordmark or omit the logo. An optional sequence of six 100 ms ticks moves a subtle highlight through the logo the first time the dashboard appears.

Menu rows have a shared width of up to 40 columns. Lip Gloss joins the logo, tagline, menu and LAN/history footer into one centered block, using the terminal's own background. The layout reserves the final content row for the brighter version label and a blank row beneath it when space permits. At 30 rows or taller, each menu item is separated by a blank row. Mouse hit testing uses the same menu dimensions, positioning and row spacing as the rendered block. Extremely short windows display a selection-following portion of the menu so that the footer and version still fit.

A background command reads the local LAN IP and counts all saved history entries at dashboard startup and whenever it is reopened. Results carry a revision so an older command cannot replace fresher information. The release check is shared with the existing updater. An available release adds the Update action to the dashboard and a notice next to the pinned version; selecting that action runs the existing verified download/install flow.

## Preview pipeline

The file browser allocates 60% of the terminal width to the list and 40% to its preview by default. It hides the pane below 80 columns. The preview is independent of marked selections, and remains focused on the cursor.

1. After each Bubble Tea update, the application compares the cursor path, metadata, pane dimensions and backend against the current preview key.
2. A changed key invalidates the previous result and increments a generation counter. A `tea.Tick` sends a debounce message after 120 ms.
3. If the generation still matches, a background `tea.Cmd` checks a synchronized 50-entry least-recently-used cache and loads or renders the file on a miss. The worker refreshes file size and modification time for the cache lookup.
4. A result message carries the generation. Only the current generation may update the view.
5. Resizing, toggling, filtering, navigating, and leaving or returning to the browser all pass through the same invalidation path.

The cache uses a map and a doubly linked list. A hit moves its entry to the front. Inserting a 51st entry evicts the least recently used result at the back. Image decoding is serialized to avoid several large allocations at once.

## Terminal detection

The configured mode or CLI override has priority. In automatic mode, tmux and SSH select half blocks. Kitty, WezTerm and Ghostty are recognized from environment markers, iTerm2 from TERM_PROGRAM, and foot from TERM. For unknown terminals with TTY stdout, Sunny opens the controlling terminal briefly in raw mode and sends a Kitty graphics query and DA1 device-attributes query. It polls for responses for approximately 100 ms, then restores terminal settings before Bubble Tea starts. A Kitty OK response selects Kitty graphics, and DA1 parameter 4 indicates Sixel support. Otherwise the fallback uses COLORTERM and TERM to select truecolor, 256 colors or metadata.

## Image backends

The common interface in `internal/preview/render.go` exposes Render, Clear, Supported and Name. It accepts a decoded Go image and available terminal cells.

- **Kitty** transmits a resized PNG as base64 in chunks of at most 4096 characters using the Kitty graphics APC. A reserved image ID lets Sunny delete its own image.
- **iTerm2** sends a resized PNG using OSC 1337 with inline=1 and pixel dimensions.
- **Sixel** encodes six-row bit planes using a 216-color RGB cube. It compresses consecutive identical sixels and caps the rendered dimensions at 800 pixels.
- **Half blocks** fit the picture to a grid of two pixels per cell. Each upper half block (▀) uses its foreground for the upper pixel and its background for the lower pixel. SGR sequences encode either RGB or an index in the 256-color cube. The image stays in Bubble Tea's text view.

Protocol images fit the available pixel rectangle using terminal cell dimensions from the Unix window-size ioctl when available and an 8×16 estimate otherwise. They are capped at 1600 pixels per side (800 for Sixel). All implementations use Go code, without a separate terminal graphics dependency. Go's standard library provides JPEG, PNG and GIF decoding, and the BSD-licensed golang.org/x/image module supplies pure-Go WebP and BMP decoders.

## Placing and clearing images

Protocol graphics are deliberately kept out of Bubble Tea's printable text. The preview header contains an internal zero-width marker carrying the generation. A custom output writer removes the marker before forwarding the normal frame. It then saves the cursor, moves to the first content cell of the preview body, writes the graphics protocol, and restores the cursor. The writer synchronizes its operations with the frame writes, while Update only publishes the desired placement through an atomic pointer.

An unchanged generation is drawn once, so spinner and status updates do not retransmit the image. When a new placement or no placement is published, the writer deletes the old Kitty ID or erases the old image rectangle and forwards the next frame. iTerm2 and Sixel also request a full screen repaint on invalidation because those protocols do not have a portable delete-by-ID command. The writer clears before leaving the alternate screen, and a deferred cleanup handles program exit. The normal Bubble Tea renderer clears half-block images as text.

The terminal must honor its protocol's image erasure behavior. Terminal multiplexers, remote connections and different terminal emulators can have differing graphics behavior, so automatic mode favors the half-block fallback inside tmux and SSH.

## Security limits

- Text reads are limited to 64 KiB and 100 lines. NUL bytes and invalid UTF-8 identify binary data. ANSI escape sequences, control characters and invisible formatting controls are stripped, preserving newlines and tabs. Displayed filenames and archive entry names are sanitized too.
- Folder listings retain at most 50 names while counting entries. ZIP inspection reads only archive metadata. TAR and TAR.GZ scan at most 50 entries and 64 MiB of decompressed input.
- Images are limited to 25 MiB on disk (configurable downward). The worker reads a bounded snapshot, calls image.DecodeConfig, and rejects dimensions greater than 100 megapixels before full decoding. Decoder panics become metadata cards. Unsupported or corrupt content receives a readable status.
- Preview files are opened read-only. Linux and macOS use nonblocking, no-follow opens to avoid following replaced symlinks or hanging on a FIFO. The preview never launches an external program or extracts an archive.

## Configuration and release

The JSON config lives in the user's platform config directory under sunny/config.json. Defaults are applied before decoding, allowing partially specified files. The command parses startup and preview flags before starting Bubble Tea. Dashboard settings include `start_screen`, `icons` and `animations`. Version is controlled by `internal/update.Version`. Package initialization resolves the linker-injected value first, then a real main module version from `runtime/debug.ReadBuildInfo()`, falling back to `dev`. Clean tags receive a leading `v` when needed. The Makefile injects the result of `git describe --tags --always --dirty`; the GitHub release workflow and GoReleaser config inject the same variable. Only stable versioned builds check for updates. Linux and macOS builds rely on CGO_ENABLED=0.
