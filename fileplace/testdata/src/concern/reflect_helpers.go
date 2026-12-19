package concern

import "reflect"

// reflect_helpers.go holds the reflection helpers several files share: its
// first part names the concern, as hugo's tpl/collections does.
func indirect(v reflect.Value) reflect.Value {
	for v.Kind() == reflect.Pointer {
		v = v.Elem()
	}
	return v
}
