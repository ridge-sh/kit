// Package slicex provides helpers for working with slices.
package slicex

// Map returns a new slice with fn applied to each item of
// in, keeping the order.
func Map[T, U any](in []T, fn func(T) U) []U {
	out := make([]U, 0, len(in))
	for _, item := range in {
		out = append(out, fn(item))
	}
	return out
}
