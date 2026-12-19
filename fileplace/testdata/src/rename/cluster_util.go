package rename // want `grabbag: cluster_util.go has a grab-bag name: fold it into peer.go, the one file that uses it`

// No name is offered: peer.go exists, and a rename would overwrite it. It
// is the one file that uses these, so they go there.
func peerURLs() []string { return nil }

func peerVersions() []string { return peerURLs() }
