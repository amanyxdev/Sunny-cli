//go:build !linux && !darwin

package preview

import "os"

func openPreview(path string) (*os.File, error) { return os.Open(path) }
