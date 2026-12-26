//go:build linux || darwin

package preview

import (
	"golang.org/x/sys/unix"
	"os"
)

// Avoid blocking on a FIFO or following a symlink substituted after listing.
func openPreview(path string) (*os.File, error) {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), path), nil
}
