package shape

import "testing"

// From prometheus: the method makes pod a synced, so no function can stand
// in for it.
func (p *pod) hasSynced() bool { return p.ready }

var _ synced = &pod{}

// From multica: env is passed as a value, not called.
func (p *pod) env() string { return "" }

// plain is called and nothing more: a function does as well.
func (p *pod) plain() bool { return p.ready } // want `receiver: method pod.plain is outside synced.go, the file that declares pod: a test adds a method to synced.go's type: make plain a function in the test`

func TestPod(t *testing.T) {
	p := &pod{}
	for _, f := range []func() string{p.env} {
		t.Log(f(), p.plain())
	}
}
