package tiny

import "path/filepath"

// CodexHomeIn is Codex's folder under home.
func CodexHomeIn(home string) string { return filepath.Join(home, ".codex") }
