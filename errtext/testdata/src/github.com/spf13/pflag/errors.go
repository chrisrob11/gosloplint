package pflag

import "fmt"

// ValueRequiredError is returned when a flag needs an argument but none
// was given.
type ValueRequiredError struct {
	specifiedName string
}

func (e *ValueRequiredError) Error() string {
	return fmt.Sprintf("flag needs an argument: --%s", e.specifiedName)
}
