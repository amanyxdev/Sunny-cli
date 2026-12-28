# Sunny ☀️

**Share files between your computer and phone, straight from your terminal.**

Sunny is a lightweight terminal file-sharing app written in Go. Browse your files, select what you want to share, and scan a QR code with your phone to start a transfer. You can also send files from your phone back to your computer.

Everything is transferred over your local network. All you need on your phone is a web browser.

## Features

- Startup dashboard with quick actions, a LAN address and transfer count, and the running version.
- Interactive terminal file browser with keyboard navigation, mouse support, and search.
- Send individual files, folders, or multiple selections across directories.
- Receive photos, videos, and documents directly from your phone.
- QR code pairing and direct transfer links.
- Live transfer progress, speed, and file sizes.
- Built-in previews for images, text, source code, folders, and archives.
- Transfer history with quick resending and access to received files.
- Built-in release updates.

## Installation

Sunny supports Linux and macOS on AMD64 and ARM64.

Install the latest stable release without Go or sudo.

```sh
curl -fsSL https://raw.githubusercontent.com/amanyxdev/Sunny-cli/main/install.sh | sh
```

The installer verifies the release checksum and installs Sunny to `~/.local/bin/sunny`.

Launch Sunny from any directory.

```sh
sunny
```

If your shell cannot find Sunny, add the installation directory to your PATH in `~/.bashrc` or `~/.zshrc`.

```sh
export PATH="$HOME/.local/bin:$PATH"
```

You can also download a binary from [GitHub Releases](https://github.com/amanyxdev/Sunny-cli/releases).

### Update

```sh
sunny --version
sunny update
```

Versioned Sunny releases check for new releases when launched. When a newer release is available, the dashboard shows an **Update** action and announces the version at the bottom. Press **u** to run the update. The file browser also supports the existing update prompt.

## Quick start

Connect your computer and phone to the same Wi-Fi or local network. Open Sunny in the directory you want to browse.

### Dashboard

Sunny starts on a dashboard with Files, History, Receive and Quit. Update appears when a newer stable release is found. Use the keyboard shortcuts or click a menu row. The last content row displays the version and any available update, with an empty row beneath it when space permits. The info line below the menu shows the LAN IP and total saved transfers.

> Screenshot placeholder — dashboard at 120×40.

To open the file browser immediately, run `sunny --files` or `sunny files`. You can also set `"start_screen": "files"` in the configuration.

### Send files

1. Press **f** on the dashboard to open Files. Highlight a file or folder. Press **Space** to mark multiple items.
2. Press **s** to start sharing.
3. Scan the displayed QR code with your phone, or open the URL in its browser.
4. Download the file and watch the transfer progress in Sunny.

Single files are downloaded in their original format. Folders and multiple selections are bundled into a ZIP archive.

### Receive files

1. Press **r** on the dashboard or in the file browser.
2. Press **Enter** to use `~/Downloads/ShareCLI/`, or **f** to choose another folder.
3. Scan the receive QR code with your phone.
4. Choose files on the mobile upload page and tap **Upload**.
5. Send additional batches using the same upload page, or press **Esc** in Sunny to end the session.

Received files are saved with unique names if an existing file has the same name. Press **o** to open the destination folder.

## Keyboard shortcuts

### Dashboard

| Key | Action |
| --- | --- |
| ↑ / ↓ or j / k | Move the menu selection |
| Enter / mouse click | Activate a menu item |
| f | Open Files |
| h | Open History |
| r | Open Receive |
| u | Update when a newer release is available |
| ? | Dashboard help |
| q / Ctrl+C | Quit |

Press **Esc** from Files, the History list, or Receive setup to return to the dashboard. Nested filters, details, folder pickers and cancellation confirmations close first.

### File browser

| Key | Action |
| --- | --- |
| ↑ / ↓ or j / k | Navigate files |
| Enter | Open a folder |
| Backspace | Go to the parent directory |
| Esc | Return to the dashboard after closing a filter |
| / | Filter files |
| Space | Toggle selection |
| a / A | Select all in the current directory / clear selection |
| s | Send files |
| r | Receive files |
| Tab / h | Open transfer history |
| p | Toggle preview |
| J / K | Scroll preview |
| ? | Help |
| u | Open an available update |
| q / Ctrl+C | Quit |

### Transfers and history

| Key | Action |
| --- | --- |
| Esc | Cancel transfer or go back |
| Enter | Return to the browser after sending, or open history details |
| f | Choose receive folder or filter history by direction |
| v | Toggle receive QR and progress view |
| r | Resend a sent history entry |
| o | Open the receive folder |
| d | Delete a history entry |
| c | Clear history (confirm with y) |

## File previews

Sunny displays a preview alongside the file browser. It supports JPEG, PNG, GIF, WebP, BMP, text, source code, directories, ZIP, TAR, and TAR.GZ archives. Image rendering uses Kitty graphics, iTerm2 inline images, Sixel, or terminal color blocks depending on your terminal.

Use a Unicode-capable terminal and a [Nerd Font](https://www.nerdfonts.com/) for the best experience with file icons.

```sh
sunny --no-preview
sunny --preview-debug
sunny --preview=kitty
```

## Configuration

You can configure Sunny in `~/.config/sunny/config.json` on Linux (or under `$XDG_CONFIG_HOME` when set), and `~/Library/Application Support/sunny/config.json` on macOS.

```json
{
  "preview": "auto",
  "preview_width": 40,
  "preview_max_image_mb": 25,
  "start_screen": "dashboard",
  "icons": true,
  "animations": true
}
```

Supported preview modes are `auto`, `kitty`, `iterm`, `sixel`, `halfblock`, and `off`.

| Dashboard setting | Default | Description |
| --- | --- | --- |
| `start_screen` | `"dashboard"` | Set to `"files"` to start in the file browser. |
| `icons` | `true` | Use Nerd Font glyphs in the dashboard. Set to `false` for plain text markers. |
| `animations` | `true` | Enable the dashboard's brief first-appearance logo shimmer. |

The dashboard shows a warm sun above the large logo at 80 columns and 32 rows or larger. Menu rows have additional spacing at 30 rows or taller. Smaller windows use the compact wordmark or omit the logo as space becomes limited.

## Transfer history

Sunny stores the latest 200 transfers locally in `~/.local/share/sunny/history.json`. Open history with **h** on the dashboard or **Tab** / **h** in Files to view sent and received files, device information, transfer status, size, and speed. You can resend files that are still available or open the folder containing received files.

## Network and privacy

Sunny uses a temporary HTTP server on your local network. Transfers require no account, cloud storage, or companion mobile app.

- Send links are single-use and expire after five minutes.
- Receive QR codes rotate after 60 seconds or when opened.
- Receive sessions expire after ten minutes of inactivity.
- The default upload limit is 4 GiB per file.

Use Sunny on a trusted network where both devices can communicate over IPv4. If a transfer fails to connect, check your firewall and router client isolation settings.

To change the per-file receive limit, set `SHARECLI_MAX_FILE_SIZE` in bytes. For example, to allow files up to 1 GiB, run:

```sh
SHARECLI_MAX_FILE_SIZE=1073741824 sunny
```

## Build from source

Requires Go 1.24 or later.

```sh
git clone https://github.com/amanyxdev/Sunny-cli.git
cd Sunny-cli
make build
./sunny
```

You can also build directly with `go build -o sunny ./cmd/sunny`, install with `go install ./cmd/sunny`, or run with `go run ./cmd/sunny`. The Makefile uses `git describe --tags --always --dirty` to inject the version. Other builds use the linker-provided version, the main Go module version when available, or `dev`. The updater requires a stable release version.

Run the tests and static checks during development.

```sh
go test ./...
go test -race ./...
go vet ./...
CGO_ENABLED=0 go build ./...
```

Built with Go, [Bubble Tea](https://github.com/charmbracelet/bubbletea), [Bubbles](https://github.com/charmbracelet/bubbles), [Lip Gloss](https://github.com/charmbracelet/lipgloss), and [go-qrcode](https://github.com/skip2/go-qrcode).
