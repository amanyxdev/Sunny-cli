//go:build !linux && !darwin

package preview

func Query() string          { return "" }
func CellPixels() (int, int) { return 8, 16 }
