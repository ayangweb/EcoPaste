package presentation

import "fmt"

var byteUnits = [...]string{"KB", "MB", "GB", "TB"}

// FormatBytes formats a byte count with binary units as file metadata shows it.
func FormatBytes(size int64) string {
	if size < 1024 {
		return fmt.Sprintf("%d B", size)
	}
	value := float64(size)
	for _, unit := range byteUnits {
		value /= 1024
		if value < 1024 {
			return fmt.Sprintf("%.1f %s", value, unit)
		}
	}
	return fmt.Sprintf("%.1f PB", value/1024)
}
