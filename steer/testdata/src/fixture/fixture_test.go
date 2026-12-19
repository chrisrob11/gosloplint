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

// fakeArchive replaces archiveBucket, the seam a concrete result would
// shut out.
type fakeArchive struct{}

func (fakeArchive) Open(string) error { return nil }

func useFakeArchive() {
	archiveBucket = func() (archiveStore, bool) { return fakeArchive{}, true }
}

// countMethod is a fixture whose Count() any a plural lookup reads by
// reflection: its signature is what the test exercises. From hugo's i18n.
type countMethod struct{}

func (countMethod) Count() any { return 32.5 }
