// Package web serves the offline phone interface.
package web

import (
	_ "embed"
	"html/template"
	"net/http"
	"os"
)

//go:embed upload.html
var uploadHTML string

var uploadTemplate = template.Must(template.New("upload").Parse(uploadHTML))

func UploadPage() http.Handler {
	hostname, err := os.Hostname()
	if err != nil || hostname == "" {
		hostname = "your computer"
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
		_ = uploadTemplate.Execute(w, hostname)
	})
}
