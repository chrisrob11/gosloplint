// Package pods matches errors of the Kubernetes client and of kube, which
// calls it.
package pods

import (
	"strings"

	"example.com/tests/kube"
)

// list's error is kube's own "forbidden: pods" or the API's: IsForbidden
// alone would miss kube's.
func list() int {
	err := kube.Fetch("pods", false)
	if err != nil && strings.HasPrefix(err.Error(), "forbidden:") { // want `package example.com/tests/kube builds errors with this text and returns the Kubernetes API's too, so one match misses half: declare a sentinel where it builds its own, return it \(wrapped with %w\), and match either, errors.Is\(err, that sentinel\) \|\| apierrors.IsForbidden\(err\), from k8s.io/apimachinery/pkg/api/errors$`
		return 403
	}
	return 500
}

// run's "executable file not found" is the container runtime's, no case of
// the Kubernetes API.
func run() int {
	err := kube.Exec("sh")
	if err != nil && strings.Contains(err.Error(), "executable file not found") { // want `exec.ErrNotFound carries this text: where`
		return 404
	}
	return 500
}
