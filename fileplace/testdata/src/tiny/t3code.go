package tiny

import "path/filepath"

// T3Code is T3 Code's folder under home.
func T3Code(home string) string { return filepath.Join(home, ".t3") }
