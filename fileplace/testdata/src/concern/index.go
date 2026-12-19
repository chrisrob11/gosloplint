package concern

import "reflect"

// Index reads an element.
func Index(v any) reflect.Value { return indirect(reflect.ValueOf(v)) }
