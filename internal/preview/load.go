// Package preview loads bounded, read-only file previews.
package preview

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"io"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Entry struct {
	Name string
	Dir  bool
}
type Result struct {
	Lines         []string
	Entries       []Entry
	Count         int
	Note          string
	Width, Height int
	Graphic       string
}

func Clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && (unicode.IsControl(r) || unicode.Is(unicode.Cf, r)) {
			return -1
		}
		return r
	}, ansi.Strip(s))
}

func Binary(b []byte) bool { return bytes.IndexByte(b, 0) >= 0 || !utf8.Valid(b) }

func Load(path string, backend Backend, cols, rows int, maxMB int64) (r Result) {
	f, err := openPreview(path)
	if err != nil {
		return Result{Note: "Preview unavailable"}
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return Result{Note: "Preview unavailable"}
	}
	if info.IsDir() {
		for {
			entries, err := f.ReadDir(128)
			for _, e := range entries {
				r.Count++
				if len(r.Entries) < 50 {
					r.Entries = append(r.Entries, Entry{e.Name(), e.IsDir()})
				}
			}
			if err != nil {
				if err != io.EOF {
					r.Note = "Directory listing incomplete"
				}
				break
			}
		}
		if r.Note != "" {
			r.Note = fmt.Sprintf("%d items (listing incomplete)", r.Count)
		} else {
			r.Note = fmt.Sprintf("%d items", r.Count)
		}
		return
	}
	if !info.Mode().IsRegular() {
		return Result{Note: "Preview unavailable"}
	}
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".bmp":
		return loadImage(f, info.Size(), maxMB, backend, cols, rows)
	}
	if ext == ".zip" {
		z, err := zip.NewReader(f, info.Size())
		if err != nil {
			return Result{Note: "Invalid ZIP archive"}
		}
		r.Count = len(z.File)
		for _, e := range z.File[:min(50, len(z.File))] {
			r.Entries = append(r.Entries, Entry{e.Name, e.FileInfo().IsDir()})
		}
		r.Note = fmt.Sprintf("%d entries", r.Count)
		return
	}
	if ext == ".tar" || ext == ".tgz" || strings.HasSuffix(strings.ToLower(path), ".tar.gz") {
		var reader io.Reader = f
		if ext != ".tar" {
			gz, err := gzip.NewReader(f)
			if err != nil {
				return Result{Note: "Invalid gzip archive"}
			}
			defer gz.Close()
			reader = gz
		}
		// Limit decompressed bytes scanned while skipping entry contents.
		tr := tar.NewReader(io.LimitReader(reader, 64*1024*1024))
		for r.Count < 50 {
			header, err := tr.Next()
			if err == io.EOF {
				r.Note = fmt.Sprintf("%d entries", r.Count)
				return
			}
			if err != nil {
				r.Note = "Archive listing incomplete"
				return
			}
			r.Count++
			r.Entries = append(r.Entries, Entry{header.Name, header.FileInfo().IsDir()})
		}
		r.Note = "First 50 entries"
		return
	}
	switch ext {
	case ".pdf":
		return Result{Note: "PDF document · page rendering is not available"}
	case ".svg", ".heic", ".avif", ".mp4", ".mov", ".mkv", ".avi", ".webm", ".m4v", ".mp3", ".wav", ".flac", ".aac", ".ogg", ".m4a", ".opus", ".tar", ".gz", ".7z", ".rar", ".xz", ".bz2", ".tgz", ".doc", ".docx", ".xls", ".xlsx", ".epub", ".ico", ".tiff":
		return Result{Note: "No content preview"}
	}
	b, err := io.ReadAll(io.LimitReader(f, 65537))
	if err != nil {
		return Result{Note: "Preview unavailable"}
	}
	truncated := len(b) > 65536
	if truncated {
		// Avoid treating a UTF-8 character crossing the read limit as binary.
		b = b[:65536]
		// Only remove a final incomplete rune, never an invalid complete rune.
		start := len(b) - 1
		for start > 0 && !utf8.RuneStart(b[start]) && len(b)-start < 4 {
			start--
		}
		if !utf8.FullRune(b[start:]) {
			b = b[:start]
		}
	}
	if Binary(b) {
		return Result{Note: "Binary file"}
	}
	lines := strings.Split(Clean(string(b)), "\n")
	r.Lines = lines[:min(100, len(lines))]
	if truncated || len(lines) > 100 {
		r.Note = "Preview truncated"
	}
	return
}
