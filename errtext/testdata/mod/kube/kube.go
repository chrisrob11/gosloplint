package kube // want package:`sentinels \[\] built \["forbidden: pods"\]`

import (
	"fmt"

	"k8s.io/client-go/rest"
)

func Fetch(kind string, allowed bool) error {
	if !allowed {
		return fmt.Errorf("forbidden: pods")
	}
	return rest.List(kind)
}

func Exec(name string) error { return rest.List(name) }
