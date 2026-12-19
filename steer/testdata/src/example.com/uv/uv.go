// Package uv is the shape of a terminal screen API whose Screen names a
// WidthMethod method.
package uv

type WidthMethod interface{ StringWidth(s string) int }

type Screen interface {
	Bounds() (w, h int)
	SetCell(x, y int, c rune)
	CellAt(x, y int) rune
	WidthMethod() WidthMethod
}
