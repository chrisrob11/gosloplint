package concern

import "reflect"

// Where filters.
func Where(v any) reflect.Value { return indirect(reflect.ValueOf(v)) }
