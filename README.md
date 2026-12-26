# Sunny ☀️

Share files between your computer and phone over your local network, directly from the terminal.

Sunny is a lightweight terminal application written in Go. Browse your files, select what you want to share, and scan a QR code on your phone to download them, or receive files from your phone. Everything runs locally, with no account, cloud storage, or companion mobile app required.

## Getting started

### Quick install (Linux and macOS)

Install the latest stable release with one command. Go is not required.

```sh
curl -fsSL https://raw.githubusercontent.com/amanyxdev/Sunny-cli/main/install.sh | sh
```

The installer downloads the [latest release](https://github.com/amanyxdev/Sunny-cli/releases/latest), verifies its SHA-256 checksum, and installs Sunny to `~/.local/bin/sunny` without requiring sudo. It supports AMD64 and ARM64 on Linux and macOS and requires curl and `sha256sum` or `shasum`.

Launch Sunny with:

```sh
sunny
```

If your shell cannot find Sunny, add the installation directory to your PATH.

```sh
export PATH="$HOME/.local/bin:$PATH"
sunny
```

Add the `export` line to your shell's startup file (such as `~/.zshrc` or `~/.bashrc`) to make the change permanent.

To install into a different directory, set `SUNNY_INSTALL_DIR`.

```sh
curl -fsSL https://raw.githubusercontent.com/amanyxdev/Sunny-cli/main/install.sh | SUNNY_INSTALL_DIR="$HOME/bin" sh
```

### Update Sunny

Check your installed version and install the latest stable release from GitHub:

```sh
sunny --version
sunny update
```

Sunny also checks for updates asynchronously when you launch a release build. If a newer version is available, the file browser displays an update popup. Press **u** to install or **Esc** to postpone. You can reopen the popup with **u** and quit and reopen Sunny after a successful update. Update prompts wait until you return to the file browser, so transfers continue uninterrupted. Sunny continues to work offline when the update check fails.

If you installed Sunny before the updater was introduced, run the curl installation command once to get a versioned release. Development builds (`go build`, `go run`, and `go install` without release linker flags) report `dev` and skip release updates.

### Build from source

With Go 1.24 or later installed, open the project directory and run:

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

## Features

- Interactive terminal file browser with keyboard and mouse navigation, search, and file previews (type and size).
- Multi-select files and folders across directories.
- QR codes and direct download links that work in your phone's browser.
- Original file downloads for single files and one streamed ZIP archive for folders or multi-select.
- Offline monochrome phone page for uploading.
- Live transfer progress, file size, and download speed.
- Receive multiple batches of photos, videos, and documents through an offline mobile upload page.
- Live per-file receive progress and collision-safe saving.
- Persistent transfer history with direction, device details, timestamps, transfer statistics, quick resending, and opening received folders.
- Single-use download links with automatic server shutdown and a five-minute send timeout.

## How to use

Use a Unicode-capable terminal (at least 50 × 15) and connect your computer and phone to the same local network. For file and navigation icons, set your terminal font to a Nerd Font Mono variant, such as JetBrainsMono Nerd Font Mono.

1. Launch Sunny from the directory you want to browse.
2. Highlight a file or folder. Press **Space** to mark multiple items.
3. Press **s** to start sharing. Multiple items and folders are automatically bundled into one ZIP archive.
4. Scan the QR code with your phone's camera, or open the displayed URL manually.
5. The phone downloads the original single file or the combined ZIP archive directly.
6. Press **Enter** to return to the browser and send more files.

### Receive from phone

1. Press **r** in the file browser.
2. Press **Enter** to confirm the default save folder, `~/Downloads/ShareCLI/`, or press **f** to choose another. Navigate folders with Enter and Backspace, then press Space to select the current folder.
3. Scan the receive QR code on your phone or open the displayed pairing URL. The code has a 60-second countdown and rotates when scanned or expired. The connected phone gets its own upload URL.
4. Tap **Choose files**, select one or more photos, videos, or documents, and tap **Upload**.
5. Watch the active file's progress on both devices. Completed files stay visible as saved rows. Choose more files on the phone to send another batch without scanning again.
6. Press **o** to open the save folder or **Esc** to end the session. A session also expires after 10 minutes without activity.

The default maximum is 4 GiB (4,294,967,296 bytes) per file. To configure a different limit, start Sunny with an environment variable, for example:

```sh
SHARECLI_MAX_FILE_SIZE=1073741824 ./sunny
```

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
| r | Receive files from a phone |
| Tab / h | Open transfer history |
| ? | Toggle help |
| u | Open an available update |
| q / Ctrl+C | Quit |

You can also use the mouse to select entries and scroll.

### Transfers

| Key | Action |
| --- | --- |
| Esc / Backspace | Cancel an active transfer |
| Enter / Esc | Return to the browser after a transfer |
| Space / k | Keep the current selection on the result screen |

### Receive

| Key | Action |
| --- | --- |
| Enter | Confirm save folder or restart an expired session |
| f | Pick another save folder |
| Enter / Backspace (picker) | Open folder / go to parent |
| Space (picker) | Choose current folder |
| ↑ / ↓ or j / k | Scroll incoming files |
| v | Toggle QR and progress view |
| o | Open the save folder |
| Esc | End session (confirm with y if receiving) |
| q / Ctrl+C | End session and quit |

### History

| Key | Action |
| --- | --- |
| ↑ / ↓ or j / k | Navigate history or scroll details |
| Enter | View transfer details or close them |
| r | Resend available files from a sent entry |
| o | Open the save folder of a received entry |
| f | Cycle direction filter (all / sent / received) |
| d | Delete an entry |
| c | Clear history (confirm with y) |
| Tab / h | Return to the file browser |
| Esc | Go back |

## Transfer history

Sunny remembers your latest 200 transfers, including their direction (↑ sent, ↓ received), status, device and browser, file paths, size, duration, and average speed. Receive history records one entry per accepted file upload and includes the save folder. Older entries are treated as sent. The History tab retains its existing r resend shortcut for sent entries. The Browser uses r to enter Receive.

History is stored locally in `~/.local/share/sunny/history.json`. Existing Share CLI installations retain access to their previous history. You can resend files that are still available on your computer.

## Network and privacy

Transfers run through a temporary local HTTP server bound to the detected LAN address. Send links are single-use and expire after five minutes. Receive QR codes are randomly generated and rotate after 60 seconds or when opened. A connected phone receives a separate upload link that stays valid for multiple uploads until the receive session expires after ten minutes without activity or you stop it. Received files are streamed to temporary files and renamed on success without overwriting existing files.

Use Sunny on a trusted local network. Both devices must be able to reach each other over IPv4. If your phone cannot connect, check your firewall and your router's client isolation settings.

## Development

```sh
go test ./...
go test -race ./...
go vet ./...
SHARECLI_LIVE_TEST=1 go test -v ./internal/server ./internal/ui -run 'TestReceive|TestPairing|TestSendMultipleUsesZIP'
```

Built with Go, Bubble Tea, Bubbles, Lip Gloss, and go-qrcode.

## Release

To publish a stable release, push a semantic version tag after merging the release changes into `main`:

```sh
git tag v0.3.1
git push origin v0.3.1
```

The release workflow runs the tests, builds binaries for Linux and macOS on AMD64 and ARM64, and publishes the binaries and their SHA-256 checksums to GitHub Releases. The installer and updater use the latest published stable release. Publish a new version tag whenever you want users to receive an update. [Browse published releases](https://github.com/amanyxdev/Sunny-cli/releases).
