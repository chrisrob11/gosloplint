package fixture

import (
	"fmt"
	"strings"
)

type result struct{ status, message, detail, fix string }

const (
	statusOK      = "ok"
	statusError   = "error"
	statusWarning = "warning"
)

// parents and epics end in the same steps with every value in them
// different: a function both call would take six parameters, harder to read
// than the copies.
func parents(orphans []string) result {
	var r result
	if len(orphans) == 0 {
		r.status = statusOK
		r.message = "All parent-child relationships valid"
		return r
	}
	r.status = statusError
	r.message = fmt.Sprintf("Found %d orphaned parent-child dependencies", len(orphans))
	r.detail = fmt.Sprintf("Examples: %s", strings.Join(orphans[:min(3, len(orphans))], ", "))
	r.fix = "Run 'doctor --fix' to remove orphaned dependencies"
	return r
}

func epics(done []string) result {
	var r result
	if len(done) == 0 {
		r.status = statusOK
		r.message = "No epics eligible for closure"
		return r
	}
	r.status = statusWarning
	r.message = fmt.Sprintf("Found %d epics ready to close", len(done))
	r.detail = fmt.Sprintf("Examples: %s", strings.Join(done[:min(5, len(done))], ", "))
	r.fix = "Run 'close <epic-id>' to close completed epics"
	return r
}
