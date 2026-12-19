package tiny

import "strings"

// reaper.go is the portable base of reaper_linux.go: the code every
// platform shares, which folding into another file would cut off from the
// family.
func reaperEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		if !strings.HasPrefix(kv, "GODEBUG=") {
			out = append(out, kv)
		}
	}
	return out
}
