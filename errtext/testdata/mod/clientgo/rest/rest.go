// Package rest stands for the Kubernetes client.
package rest

import "errors"

var errNoKind = errors.New("no kind given")

func List(kind string) error {
	if kind == "" {
		return errNoKind
	}
	return nil
}
