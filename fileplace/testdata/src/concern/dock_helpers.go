package concern // want `grabbag: dock_helpers.go has a grab-bag name: rename it for its concern \(dock_item.go, say\); a declaration that is not part of it goes to the file of the code that uses it`

// DockItem is declared in a helpers file used from one file only.
type DockItem struct{ Name string }
