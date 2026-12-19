package tiny

import "path/filepath"

// claude.go, codex.go and t3code.go each hold one app's folder: a package
// kept a file per app, each file's function of one signature.
func ClaudeDirIn(home string) string { return filepath.Join(home, ".claude") }
