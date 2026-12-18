package kube

import "k8s.io/client-go/dynamic"

// Suspend is this module's own call into the Kubernetes client: its error
// is the client's.
func Suspend(name string) error { return dynamic.Delete(name) }
