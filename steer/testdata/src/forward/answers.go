package forward

// Plan's two questions share today's answer, not their meaning. Not
// reported. From pentagi's checker.go.
type Plan struct{ installed bool }

func (p Plan) CanFactoryReset() bool { return p.installed }
func (p Plan) CanRemoveAll() bool    { return p.CanFactoryReset() }

// IsRunning asks the fact IsAlive does.
func (p Plan) IsAlive() bool   { return p.installed }
func (p Plan) IsRunning() bool { return p.IsAlive() } // want `alias: Plan.IsRunning only calls Plan.IsAlive`

// ValidateConflictTable is a narrow export of a general function other code
// here calls by its own name. From beads' conflicts.go.
func ValidateConflictTable(s string) error { return validateTable(s) } // want `alias: ValidateConflictTable only calls the unexported validateTable, .* and validateTable has other callers here: keep the one name that says what it does, either by exporting validateTable under its own name or by renaming it to ValidateConflictTable, and delete the other`

func validateTable(s string) error { return nil }

func dropTable(s string) error {
	if err := validateTable(s); err != nil {
		return err
	}
	return nil
}
