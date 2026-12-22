# Change log — Receive mode

## 1. Summary

Sunny now supports transfers in both directions over its temporary local HTTP server.
The receive mode accepts several files and batches from phones through an embedded mobile web page.
Uploads stream to disk with unique temporary files and collision-safe final names. Progress appears in both the terminal and the phone browser.
History records received files alongside existing sent transfers, with a direction filter and a shortcut to open received folders.

## 2. Files changed

| File | Reason |
| --- | --- |
| `internal/server/receive.go` | Implement the temporary receive server, streaming uploads, session lifetime, progress events and receive history. |
| `internal/server/rename_linux.go` | Use Linux's atomic exclusive rename to publish complete files safely. |
| `internal/server/rename_darwin.go` | Use the equivalent exclusive rename on macOS. |
| `internal/server/receive_test.go` | Cover concurrent uploads, collisions, invalid tokens, empty and oversized files, long names, interruption, bad save folders and idle expiry. |
| `internal/web/upload.go` | Embed the HTML in the Go binary and safely provide the computer's hostname. |
| `internal/web/upload.html` | Provide the offline phone file picker, queue, upload progress, results and retry controls. |
| `internal/ui/receive.go` | Add save-folder selection, QR display, progress view, session controls and opening folders. |
| `internal/ui/ui.go` | Connect receive mode and its messages to the existing Browser and Bubble Tea model. |
| `internal/ui/receive_test.go` | Test folder selection, history filtering and the live receive/cancel flow. |
| `internal/history/history.go` | Extend the JSON format with direction and save folder, and normalize older entries. |
| `internal/ui/history.go` | Show direction arrows, cycle filters, and open received folders while preserving resend. |
| `go.mod` | Mark the existing x/sys dependency as direct because the exclusive rename calls use it. |
| `README.md` | Explain the receive workflow, keybindings, limits and test commands. |
| `HOW_IT_WORKS.md` | Explain the receive architecture, streaming, temporary files, sanitizing, progress and history. |
| `docs/CHANGES_receive_mode.md` | Record the implementation and how to test it. |

## 3. What I did step by step

1. Read the existing download server, LAN detection, Bubble Tea model and history code. Ran the existing Go tests to establish that the project was working.
2. Added a separate receive server that creates and checks the save folder, binds to a random port on the chosen IPv4 address and generates a new crypto/rand token.
3. Implemented the multipart upload handler. It reads a file in small chunks, writes each chunk to a unique .part file and publishes the result with an exclusive rename. Added the size limit, safe names, activity timeout and progress events. Tested the endpoint with curl, including two uploads with the same filename.
4. Added the embedded HTML template. It uses the phone's file picker, creates a list of chosen files, sends each using XMLHttpRequest and updates progress bars. Checked JavaScript syntax with Node and retrieved the page over HTTP with curl. Verified an empty-file upload.
5. Added receive setup and progress screens using Bubble Tea and the current Lip Gloss colors. Reused the file browser for picking a directory, added a message command that consumes server events and implemented cancellation, opening the folder and QR toggling. Ran the server and UI tests.
6. Added direction and save folder to history and connected receive completion to the existing JSON store. Updated the History rows, filter and shortcuts. Kept r for resending in History because r opens Receive only from Browser.
7. Added focused regression tests and a live integration test, then tested the complete flow using the actual TUI model and local HTTP server. Tested explicit cancellation while a request was in progress. Ran the compiled terminal program through receive setup, Esc and quit. Used curl to test two simultaneous requests, filename collisions, a wrong token, an oversized request, a disconnected client and a 2 GiB upload. Verified the large file by SHA-256.
8. Updated the user documentation and wrote this log after testing.

## 4. Key code explained

The following snippets show the important parts of the actual functions, with surrounding error handling omitted for readability.

### `Receiver.upload` — streaming the file

Location: `internal/server/receive.go`

```go
r.Body = http.MaxBytesReader(w, r.Body, t.options.MaxFileSize+(1<<20))
reader, err := r.MultipartReader()
part, err := reader.NextPart()
// Validate the part and create the temporary file.
buf := make([]byte, 64*1024)
for {
    n, readErr := part.Read(buf)
    // Validate n against the remaining file-size limit.
    written, writeErr := file.Write(buf[:n])
    event.Bytes += int64(written)
    // Report progress and handle write/read errors.
    if readErr == io.EOF {
        break
    }
}
```

The multipart reader gives Go access to the uploaded file without parsing the whole request into memory. The fixed-size buffer is reused repeatedly. The server counts the bytes written to disk and checks the limit as it goes. Once the full multipart request is valid and the file is closed, the server can publish it.

### `publishFile` — safe final filename

Location: `internal/server/receive.go`

```go
for i := 0; ; i++ {
    candidate := name
    if i > 0 {
        candidate = fmt.Sprintf("%s (%d)%s", stem, i, ext)
    }
    path := filepath.Join(folder, candidate)
    err := renameExclusive(temp, path)
    if errors.Is(err, os.ErrExist) {
        continue
    }
    return path, err
}
```

A normal rename can overwrite another file. The operating-system-specific exclusive rename functions return an error when the destination already exists. This loop tries a new name until the rename succeeds or returns a different error. Since the temporary file is closed first, the final filename only appears when its contents are complete.

### `waitReceive` — progress messages

Location: `internal/ui/receive.go`

```go
func waitReceive(session *server.Receiver) tea.Cmd {
    return func() tea.Msg {
        event, ok := <-session.Events
        return receiveEventMsg{session, event, ok}
    }
}
```

Bubble Tea runs the command, waits for the next event from the server channel and passes it into Update. Update finds the incoming file by its unique ID and updates the row. It returns another waitReceive command so it can receive the next event. The HTTP handler can keep copying bytes while the UI processes keyboard input. When the session closes, the channel closes, and the model stops waiting.

## 5. Problems hit and how they were fixed

- The restricted development environment blocked opening a local listener. The local HTTP tests were rerun with socket access permitted. The same curl calls then successfully reached the server.
- Some Go build operations attempted to write into the environment's read-only build cache. A writable temporary cache (`GOCACHE=/tmp/sharecli-go-cache`) resolved that.
- Adding the UI integration test exposed a Go name conflict between the imported bytes package and the existing UI helper named bytes. The test import now uses the alias stdbytes.
- Simultaneous uploads need an atomic collision check. The server uses exclusive rename on Linux and macOS, which avoids overwriting files even when another request already claimed the requested filename.
- The receive URL is slightly longer than a send URL, so it can require a larger QR code. Adjusted the layout to prioritize the QR at the default terminal size and added a live check for its presence.
- A connection may close after some data has been written. The handler removes the temporary file in deferred cleanup and waits for handlers to exit during session shutdown. The disconnect and cancellation tests verified the cleanup.

## 6. How to test

### Automated tests and build

Run these commands from the project directory.

```sh
go test ./...
go test -race ./...
go vet ./...
SHARECLI_LIVE_TEST=1 go test -race -v ./internal/server ./internal/ui -run 'TestReceive|TestPairing|TestSendMultipleUsesZIP'
go build -o sunny ./cmd/sunny
./sunny
```

The live tests require permission to open local IPv4 sockets. They exercise the model, embedded page, upload, output contents, history, idle expiry, and cancellation while a request is still open.

### Curl smoke test

Start Sunny, press r, choose a test save folder and confirm it. In another terminal, enter the displayed pairing URL when prompted. The first GET resolves the pairing URL to the connected upload URL. Use that upload URL for both POST requests.

```sh
read -r PAIRING_URL
URL=$(curl -sS -o /dev/null -w '%{redirect_url}' "$PAIRING_URL")
printf 'hello from curl\n' > /tmp/sunny-test.txt
curl -f -F 'file=@/tmp/sunny-test.txt' "$URL"
curl -f -F 'file=@/tmp/sunny-test.txt' "$URL"
curl -i -F 'file=@/tmp/sunny-test.txt' "$URL/wrong"
truncate -s 0 /tmp/sunny-empty.txt
curl -f -F 'file=@/tmp/sunny-empty.txt' "$URL"
```

The folder should contain sunny-test.txt, sunny-test (1).txt, and the empty file. The wrong URL should return 404. Use the URL again for every request until the session ends.

For an interruption and a large-file test, use a destination with at least 2 GiB of free space. The following commands create a sparse source, interrupt an upload, then send the whole file.

```sh
truncate -s 2147483648 /tmp/sunny-large.bin
curl --limit-rate 100k --max-time 1 -F 'file=@/tmp/sunny-large.bin;filename=interrupted.bin' "$URL"
curl -f -F 'file=@/tmp/sunny-large.bin' "$URL"
sha256sum /tmp/sunny-large.bin
```

The interrupted request should time out, leaving no interrupted.bin or hidden .part file in the destination. Run `sha256sum` on the received sunny-large.bin and compare the checksums. On macOS, use `shasum -a 256` instead.

To verify the configurable limit, exit Sunny and run the following command. Start a fresh receive session and attempt to upload any file larger than 1 MiB. The phone should show a failed upload with a file-size error, and the destination should contain no partial file.

```sh
SHARECLI_MAX_FILE_SIZE=1048576 ./sunny
```

### Android Chrome

1. Connect the Android phone and laptop to the same Wi-Fi. Launch Sunny, press r and confirm a writable save folder.
2. Scan the QR code with the camera or paste the URL into Chrome. Confirm the page shows the laptop hostname.
3. Tap Choose files. Select several photos and a document (or select several files using the Android file picker).
4. Confirm the names and sizes appear before uploading. Tap Upload and watch the per-file and overall progress on Chrome and the terminal.
5. Check for green saved states. Choose another batch including a large video, ideally around 2 GB if you have one and sufficient free space.
6. Verify the saved files open on the laptop. Attempt to upload the same filename again and check that a numbered copy is created.
7. During a separate large upload, turn off Wi-Fi. Verify that no .part file remains after the server detects the disconnect. Reconnect and retry. If the session expired, scan the new QR.
8. Press o in the terminal to open the save folder. Press Esc to leave Receive, open History using h, press f twice to filter received entries, and verify the device, file, status and folder details.

### iPhone Safari

1. Connect the iPhone to the same Wi-Fi as the laptop. Launch a fresh receive session and open the QR using the iPhone camera and Safari.
2. Tap Choose files and select multiple items from Photo Library or Browse in Files. Include photos, a video and a document where supported by the picker. A second batch can use another source.
3. Confirm the selected sizes and tap Upload. Check individual and overall progress and the green saved states.
4. Send a large video (around 2 GB if available) stored locally on the iPhone. Keep Safari in the foreground until the upload finishes. Verify the laptop can open the saved video.
5. Re-select a successfully uploaded file and check that the second copy has a numbered filename. For a separate upload, briefly disable Wi-Fi and use Retry after reconnecting if the session remains open.
6. Send another batch using the same URL. Press Esc in the terminal while receiving and check the confirmation prompt. Select n to continue or y to stop and remove the incomplete file.
7. Open History and filter for received entries. Check the iPhone/Safari device information, transfer size, duration and folder. Press o to open the folder.

### What was verified during development

The original and new Go tests passed. The race-detector tests, live LAN receive/cancel tests, build, vet, Node syntax check and compiled TUI launch passed. Curl successfully uploaded an empty file, two concurrent files with the same name, and a 2 GiB file with matching SHA-256. The wrong token and over-limit requests returned 404 and 413, an interrupted upload left no .part files, and an unwritable directory was rejected before the listener started. The Android and iPhone procedures above require physical phones and were not run in the development environment.

## 7. Known limitations and next ideas

- Receive links use unencrypted local HTTP. Use a trusted network, as with the send mode.
- A received history entry corresponds to a single accepted file request, including a retry attempt. The History store keeps the most recent 200 records.
- Device labels are based on User-Agent strings, so an iPad in desktop mode may appear as Unknown.
- Retry restarts the entire failed file. If the connection drops after the server has saved a file but before the browser sees success, retry may create a numbered duplicate.
- The server uses an exclusive rename supported by modern Linux and macOS filesystems. A filesystem that does not support the operation will report a save error.
- A force kill or power loss may leave hidden .part files. Normal interruption and shutdown remove them.
- On a small terminal, use v to switch back to the QR code.
- Future ideas include resumable uploads, batch grouping in history, and browser-driven cancellation of individual files.

## Follow-up — monochrome page, stable progress, format choice and QR rotation

The phone upload page now uses a Zinc-style monochrome palette. Each row reserves a small progress slot, hides its bar when done, and retains the filename and result. It updates only the active file's integer percentage rather than updating the entire list on every progress event. Completed files release their browser File reference. The terminal progress view also keeps completed rows, hides their loading bars, and stays top-aligned after the first upload.

Sending multiple selected items now offers d/Enter for individual browser downloads or z for a single ZIP. The individual mode serves a monochrome page with native attachment links. Selected regular files retain their formats and names, and folders download as separate ZIPs.

Receive QR codes rotate after 60 seconds and after a successful pairing. A phone is redirected to its own upload URL. This allows another phone to scan a fresh QR and lets the first phone continue uploading without scanning again. An idle session still ends after ten minutes. Press Enter to start another session.

The updated live tests verify the QR rotation following a scan, repeated uploads through the existing phone URL, terminal progress visibility, and two direct original-file downloads. The race detector, Go build and vet passed. A simulated browser JavaScript test verified sequential uploads, retaining saved rows, one active progress bar, failure and retry. Physical phone rendering and download behavior still require device testing.


## Follow-up — one Download All button

Individual multi-file sends now show a single Download All control with a list of filenames and per-file status. The button initiates the native attachment requests from one user gesture. Browsers may prompt for permission to download multiple files. When a download fails or does not start, the same control becomes Download remaining and retries only unfinished files. Single files and combined ZIPs continue to open directly as native downloads.

Duplicate attachment names receive numbered suffixes so each file can be saved separately. Individual-download sessions now expire after five minutes of inactivity, allowing large active transfers to continue. The Go tests, race detector, vet, and live test with twelve files over four concurrent connections passed. A simulated JavaScript test verified missed-download detection, retry of unfinished files only, and the final completion state.

## Follow-up — Chrome recovery after a completed send

The local history for a reported three-PDF failure recorded successful delivery of all three files. The source PDFs passed qpdf structural validation. The previous direct handler rejected a repeated GET with HTTP 409, which could cause a browser-managed retry to fail even when Sunny had already recorded the file as sent.

Completed individual downloads now support recovery requests through the same attachment URL during the existing session and status grace period. Regular-file recovery uses Go's ServeContent to support byte ranges and preserves the correct MIME type. A request that arrives while its initial transfer is still active waits for that transfer result. Completed entries stay disabled on the phone page, and recovery requests do not increment the transfer count or add duplicate history entries. Failed direct requests now retain their underlying error in local history.

A loopback test used the three original PDF files, confirmed their full SHA-256 checksums, and verified concurrent repeat requests and a byte-range retry. All three entries remained completed with one recorded original attempt each. The exact error from Chrome's Downloads screen was not available because no Android phone was connected through ADB.


## Follow-up — automatic sequential downloads

The individual-download phone page now acts as a hidden coordinator. Scanning the QR attempts the first unfinished attachment automatically. It waits for server-confirmed delivery, pauses one second and starts the next file. An interrupted file is retried once before advancing, and a blocked automatic download exposes a single Continue downloads control. The normal flow shows no file list or buttons.

The direct server serializes attachment GET requests using a one-slot gate, so concurrent browser requests and native recovery requests wait their turn. Status requests are independent of that gate. Single-file and combined ZIP modes continue to serve native attachments directly.

The regression tests verify that a blocked first response prevents the second attachment from starting, and that all bytes and file counts remain correct. A simulated five-file phone queue verified the delay, automatic start, failure retry, blocked-download recovery and completion.


## Follow-up — restore combined ZIP downloads

Removed the individual multi-file send mode, its browser coordinator, its separate download routes and the send-format choice. Pressing s now starts one transfer immediately. Multiple selected items and folders produce one streamed ZIP archive, while a single regular file retains its original format. History resend follows the same rule. Receive mode and its embedded phone upload interface remain available.
