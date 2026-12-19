package concern // want `grabbag: dock_helpers.go has a grab-bag name: if its declarations serve one concern, rename the file for it \(dock_item.go, say\)`

// DockItem is declared in a helpers file used from one file only.
type DockItem struct{ Name string }
