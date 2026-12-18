package fixture

// fakeDialer makes dialer a seam for tests, not an interface hiding one
// type.
type fakeDialer struct{}

func (fakeDialer) Dial() Shape { return &Circle{} }

// fakeLogs embeds LogController: a test double, so a second
// implementation.
type fakeLogs struct{ LogController }

func testDiscovery(c k8s) Discovery { return Discovery{client: c} }

// request builds a fixture for an API taking map[string]any: a test's
// map is not reported.
func request(id string) map[string]any {
	return map[string]any{"id": id, "kind": "user"}
}
