package rename // want `grabbag: cluster_util.go has a grab-bag name: move each declaration into the file of the type it serves`

// No name is offered: peer.go exists, and a rename would overwrite it.
func peerURLs() []string { return nil }

func peerVersions() []string { return peerURLs() }
