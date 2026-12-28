package ui

import (
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/bubbles/list"
)

const (
	// Nerd Fonts glyphs from the Font Awesome icon set.
	iconSun      = "\uf185" // nf-fa-sun_o
	iconFolder   = "\uf07b" // nf-fa-folder
	iconFile     = "\uf15b" // nf-fa-file
	iconImage    = "\uf1c5" // nf-fa-file_image_o
	iconVideo    = "\uf1c8" // nf-fa-file_video_o
	iconAudio    = "\uf1c7" // nf-fa-file_audio_o
	iconArchive  = "\uf1c6" // nf-fa-file_archive_o
	iconPDF      = "\uf1c1" // nf-fa-file_pdf_o
	iconDocument = "\uf15c" // nf-fa-file_text
	iconSheet    = "\uf1c3" // nf-fa-file_excel_o
	iconCode     = "\uf1c9" // nf-fa-file_code_o
	iconSend     = "\uf062" // nf-fa-arrow_up
	iconReceive  = "\uf063" // nf-fa-arrow_down
	iconHistory  = "\uf1da" // nf-fa-history
	iconUpdate   = "\uf021" // nf-fa-refresh
	iconQuit     = "\uf011" // nf-fa-power_off
)

// fileIcon chooses a Nerd Font glyph from the file extension (or directory type).
func fileIcon(name string, isDir bool) string {
	if isDir {
		return iconFolder
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".svg", ".bmp", ".ico", ".heic", ".avif", ".tiff":
		return iconImage
	case ".mp4", ".mov", ".mkv", ".avi", ".webm", ".m4v":
		return iconVideo
	case ".mp3", ".wav", ".flac", ".aac", ".ogg", ".m4a", ".opus":
		return iconAudio
	case ".zip", ".tar", ".gz", ".7z", ".rar", ".xz", ".bz2", ".tgz":
		return iconArchive
	case ".pdf", ".epub":
		return iconPDF
	case ".txt", ".md", ".doc", ".docx", ".odt", ".rtf":
		return iconDocument
	case ".csv", ".xls", ".xlsx", ".ods":
		return iconSheet
	case ".go", ".js", ".jsx", ".ts", ".tsx", ".py", ".rs", ".c", ".cpp", ".h", ".java", ".html", ".css", ".sh", ".json", ".yaml", ".yml", ".toml", ".sql", ".rb", ".php":
		return iconCode
	default:
		return iconFile
	}
}

// Keep fuzzy search matches on the filename, after the four-rune title prefix.
func fileFilter(term string, targets []string) []list.Rank {
	ranks := list.DefaultFilter(term, targets)
	for _, rank := range ranks {
		for j, index := range rank.MatchedIndexes {
			rank.MatchedIndexes[j] = 4 + utf8.RuneCountInString(targets[rank.Index][:index])
		}
	}
	return ranks
}
