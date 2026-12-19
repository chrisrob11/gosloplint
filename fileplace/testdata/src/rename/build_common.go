package rename // want `grabbag: build_common.go has a grab-bag name: move each declaration into the file of the type it serves`

// No name is offered: build_windows.go would build on Windows alone.
type BuildWindows struct{ Count int }
