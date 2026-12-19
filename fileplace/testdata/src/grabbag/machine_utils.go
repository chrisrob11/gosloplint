//go:build !plan9

package bag

// machine_utils.go builds only under a constraint, beside variants for
// other platforms: moving its function into its caller's file would clash
// with theirs. Not reported.
func machineID() string { return "id" }
