// Package viewport keeps a focused row or card visible while navigating.
package viewport

// Reveal returns the nearest offset that shows [start, end) in full.
// Use the same units for all arguments, such as pixels or rows.
func Reveal(offset, start, end, size, total int) int {
	return min(max(0, total-size), max(0, end-size, min(offset, start)))
}
