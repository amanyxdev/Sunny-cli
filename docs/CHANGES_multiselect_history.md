# Multi-select, return flow and transfer history

## 1. Summary

- Added keyboard-driven multi-select, highlighted checkmarks, a live count and size, plus one streamed ZIP for mixed selections.
- Added a result screen for completed, failed and cancelled transfers, with a keep-selection toggle.
- Added persistent transfer history with mobile device and browser detection, details, resend, delete and confirmed clearing.
- Preserved the Catppuccin Mocha theme and single-file download behavior.

## 2. Files changed

| File | Reason |
| --- | --- |
| `internal/server/server.go` | Validate multiple sources, stream one archive and finalize status and history once per accepted GET. |
| `internal/server/server_test.go` | Adapt existing handler tests and cover ZIP collisions, deleted files, concurrent GETs, interruption and cancellation. |
| `internal/ui/ui.go` | Integrate selection, tab switching, result navigation and history-aware transfer startup. |
| `internal/ui/selection.go` | Store selection state, customize list rendering and measure folder sizes asynchronously. |
| `internal/ui/history.go` | Render grouped history and details, and handle resend, delete and clear confirmation. |
| `internal/ui/ui_test.go` | Verify selection, result navigation and history UI actions with Bubble Tea key messages. |
| `internal/history/history.go` | Define history metadata, detect User-Agents and persist capped JSON history atomically. |
| `internal/history/history_test.go` | Test device/browser detection, remote IP extraction and persistence operations. |
| `README.md` | Describe new usage, keybindings and test commands. |
| `HOW_IT_WORKS.md` | Extend the architecture explanation with the new features and design choices. |
| `docs/CHANGES_multiselect_history.md` | Record this round's changes, implementation order and verification. |

## 3. What I did, step by step

1. Read the existing app and confirmed the Go modules were already available.
2. Reworked server preparation to accept a slice of paths and measure all sources. Kept the original single-path function as a wrapper.
3. Changed the ZIP writer to iterate over the prepared sources. Added unique top-level names for basename collisions.
4. Added the browser's selection map and embedded Bubbles list delegate, along with Space, a and A handling. Folder measurements use commands to keep the terminal responsive. Added the selection counter and updated the help.
5. Ran the package tests, added a multiple-item ZIP regression test, built the first stage, and launched it in a terminal. Verified marking consecutive items and the counter.
6. Added the terminal Cancelled state and changed interrupted downloads to end the transfer. Added the result screen, the default clear-selection behavior and the keep-selection toggle.
7. Built and ran the second stage. The restricted network produced a real startup error, which exercised the failure screen. Toggling keep selection and returning preserved the marked item.
8. Created the history package, including User-Agent parsing, the JSON entry type and a capped store. Connected the accepted GET and terminal status transitions to the store.
9. Added the History tab, grouped rows, details, resend of available paths, deletion and clear confirmation.
10. Built and launched the third stage. Verified tab switching and the empty history screen. Added history, HTTP lifecycle and UI tests, then ran the full suite, race detector and vet. Launched the final app via go run and checked select-all, clear-selection, tab switching and quitting.
11. Updated the README and architecture document and wrote this change log after verification.

## 4. Key code explained

### Selection state and fallback

The browser keeps selected paths in a map. This avoids tying the selection to transient list indices when filtering or paginating.

```go
type selection struct {
    size     int64
    pending  bool
    err      error
    revision uint64
}
```

`selectedPaths` collects and sorts the map keys. If the map is empty, it uses the item at the cursor. The revision field protects against late folder size measurements after an item is unmarked.

### One ZIP writer for many items

```go
archive := zip.NewWriter(w)
for _, item := range items {
    // Walk this source and write its directories and files into archive.
}
return archive.Close()
```

The actual loop in `streamZip` uses `filepath.WalkDir`, `zip.FileInfoHeader` and `io.Copy`. Since the writer is the HTTP response, all sources go into one continuous ZIP stream. The close writes the final archive directory.

### An accepted request owns the history entry

```go
entry := history.NewEntry(r, records, total)
t.entry = &entry
t.saveHistoryLocked()
```

The handler executes these lines after claiming the token under a mutex. The record starts as sending and the same ID is updated by `finishHistoryLocked` after completion, failure or cancellation. The store serializes the JSON to a private temporary file and atomically renames it to the final history path, so interrupted writes leave the previous snapshot intact.

## 5. Problems hit and how they were fixed

- The workspace contains an unusable Git metadata directory. A normal binary build failed during VCS stamping. Building and running with `-buildvcs=false` succeeded. A normal Git checkout can use the regular commands.
- The restricted environment rejects LAN discovery and TCP socket creation. The app's network failure produced a result screen, and the actual HTTP handler was tested with `httptest.ResponseRecorder` and a blocking writer. This exercised accepted requests, duplicate GETs, failed writes, cancellation, metadata persistence and ZIP contents without opening a socket.
- Items from different directories can have the same name. The archive preparation assigns a numeric suffix when a top-level name collides, preserving both files.
- Folder sizes can arrive after an item has been cleared. Revision numbers ensure that stale measurement messages cannot modify a newer selection.

## 6. How to test

### Automated checks

Run from the root of the project:

```sh
go test ./...
go test -race ./...
go vet ./...
go build -o sunny ./cmd/sunny
go run ./cmd/sunny
```

If Go reports a VCS stamping error in a workspace with incomplete Git metadata, use:

```sh
go build -buildvcs=false -o sunny ./cmd/sunny
go run -buildvcs=false ./cmd/sunny
```

The full package tests, race detector, vet, binary builds with VCS stamping disabled and terminal launch checks passed during this round. The real-phone steps below require a network-enabled laptop and physical devices. They were not run in the restricted workspace.

### Prepare a test directory

```sh
mkdir -p /tmp/sunny-demo/photos/empty
printf 'hello from Sunny\n' > /tmp/sunny-demo/hello.txt
printf 'second file\n' > /tmp/sunny-demo/second.txt
printf 'sample picture data\n' > /tmp/sunny-demo/photos/sample.txt
go build -o /tmp/sunny-demo-app ./cmd/sunny
cd /tmp/sunny-demo
/tmp/sunny-demo-app
```

1. Press Space on two entries. Check that both display a green checkmark and the bottom count and size update. Press a to mark the whole directory, then A to clear it.
2. Highlight one file with no marks and press s. The phone should download the original file. Mark both text files and the photos folder, then send again. The phone should receive one `sunny-selection.zip` with both files, the photos folder and the empty directory.
3. Mark an item and delete it from a second terminal before pressing s. The result screen should display a friendly failure. Recreate the test file afterward.
4. On a result screen, press Enter with keep selection off and confirm the counter resets. Repeat with Space enabled before pressing Enter and confirm the marks remain. Check Esc returns as well.
5. Start a transfer and press Esc before downloading. Check the Cancelled result and confirm the displayed URL no longer works. Send again and verify the URL changes.

### Android

1. Connect both your laptop and Android phone to the same Wi-Fi.
2. In Sunny, select one file and press s. Scan the QR with the Android camera or enter the URL in Chrome.
3. Download the file and confirm its contents. In the app, press Enter then h. The history row should show Android, the phone's LAN IP, the size, speed and green status dot.
4. Press Enter on the record to check Chrome, the original paths, timestamp and duration. Press Esc and r to resend.
5. Send a larger file, start downloading, and turn off Wi-Fi midway. Confirm the result becomes Failed and no second GET is accepted for that link. Reconnect and resend using a fresh link.

### iPhone

1. Connect your iPhone to the same Wi-Fi as the laptop.
2. Mark a mix of files and folders, press s, and open the QR link with Safari using the camera.
3. Check that a single ZIP downloads. Open it in Files and verify the expected items.
4. Return to Browser and open History. Details should report iPhone and Safari unless the browser uses a different User-Agent. Check the IP and item count.
5. Start a large download and press Esc on the laptop to cancel. The history entry should end as cancelled and use a yellow status dot.

### History controls and persistence

- Quit and reopen Sunny. The completed records should still be visible and grouped by Today, Yesterday or a date.
- On a previous multi-item record, remove one source from the laptop. Press r and check that the remaining files are offered with a missing-item message. If all items are missing, the app should keep you in History and display a friendly message.
- Press d to delete one entry. Press c and then n to cancel clearing. Press c and then y to actually clear history. Check the empty state and that your original files are still present.
- Inspect `~/.local/share/sunny/history.json` if desired. It should contain metadata, no transfer tokens or file contents, and at most 200 entries.

## 7. Known limitations and what could be added next

- Real Wi-Fi delivery, port shutdown and phone QR scanning still need the physical-device tests above. The development workspace blocks network sockets.
- User-Agent detection is heuristic. iPad desktop-mode Safari may appear as Unknown, and browsers can change their identification.
- Folder totals and speeds use uncompressed bytes processed. Edited files are revalidated before sending and size changes during transfer can fail the response.
- A folder and its descendants can both be marked, which archives both explicitly selected paths. Future work could offer an option to collapse overlapping selections.
- A process terminated abruptly can leave an entry with status sending. Graceful completion, failure and cancellation all finalize it. A future crash-recovery mechanism could resolve orphaned records safely.
- History allows only resending files presently accessible on the laptop. It does not retain copies, and a previously transferred file may have changed.
