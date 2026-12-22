# Sunny ☀️

Share files from your computer to your phone over your local network, directly from the terminal.

Sunny is a lightweight terminal application written in Go. Browse your files, select what you want to share, and scan a QR code on your phone to download them. Everything runs locally, with no account, cloud storage, or companion mobile app required.

## Features

- Interactive terminal file browser with keyboard and mouse navigation, search, and file previews (type and size).
- Multi-select files and folders across directories.
- QR codes and direct download links that work in your phone's browser.
- Original file downloads for single files and streamed ZIP archives for folders and multiple items.
- Live transfer progress, file size, and download speed.
- Persistent transfer history with device details, timestamps, transfer statistics, and quick resending.
- Single-use download links with automatic server shutdown and a five-minute transfer timeout.

## Getting started

### Requirements

- Go 1.24 or later to build from source.
- Linux or macOS and a Unicode-capable terminal (at least 50 × 15).
- A computer and phone connected to the same local network.

### Build from source

Open the project directory and run:

```sh
go build -o sunny ./cmd/sunny
./sunny
```

To install Sunny globally from the project directory:

```sh
go install ./cmd/sunny
```

Make sure your Go binary directory is on your PATH. You can then launch Sunny from any directory:

```sh
sunny
```

You can also run it directly during development:

```sh
go run ./cmd/sunny
```

## How to use

1. Launch Sunny from the directory you want to browse.
2. Highlight a file or folder. Press **Space** to mark multiple items.
3. Press **s** to start sharing.
4. Scan the QR code with your phone's camera, or open the displayed URL manually.
5. Download the file or ZIP archive in your phone's browser.
6. Press **Enter** to return to the browser and send more files.

## Keyboard shortcuts

### File browser

| Key | Action |
| --- | --- |
| ↑ / ↓ or j / k | Move through files |
| Enter | Open folder or confirm filter |
| Backspace | Go to parent directory |
| / | Filter files |
| Space | Toggle selection and move down |
| a | Select all items in the current directory |
| A | Clear selection |
| s | Share selected items or the highlighted item |
| Tab / h | Open transfer history |
| ? | Toggle help |
| q / Ctrl+C | Quit |

You can also use the mouse to select entries and scroll.

### Transfers

| Key | Action |
| --- | --- |
| Esc / Backspace | Cancel an active transfer |
| Enter / Esc | Return to the browser after a transfer |
| Space / k | Keep the current selection on the result screen |

### History

| Key | Action |
| --- | --- |
| ↑ / ↓ or j / k | Navigate history or scroll details |
| Enter | View transfer details or close them |
| r | Resend available files from an entry |
| d | Delete an entry |
| c | Clear history (confirm with y) |
| Tab / h | Return to the file browser |
| Esc | Go back |

## Transfer history

Sunny remembers your latest 200 transfers, including their status, device and browser, original file paths, size, duration, and average speed.

History is stored locally in `~/.local/share/sunny/history.json`. Existing Share CLI installations retain access to their previous history. You can resend files that are still available on your computer.

## Network and privacy

Transfers run through a temporary local HTTP server. Each transfer uses a randomly generated, single-use link, and the server shuts down when the transfer finishes, fails, is cancelled, or expires.

Use Sunny on a trusted local network. Both devices must be able to reach each other over IPv4. If your phone cannot connect, check your firewall and your router's client isolation settings.

## Development

```sh
go test ./...
go test -race ./...
go vet ./...
```

Built with Go, Bubble Tea, Bubbles, Lip Gloss, and go-qrcode.

## Release

**v0.1.0** — Initial release.
