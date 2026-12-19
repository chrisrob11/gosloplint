package concern // want `grabbag: cluster_util.go has a grab-bag name: if its declarations serve one concern, rename the file for it \(peer.go, say\)`

// cluster_util.go is cohesive peer code under a generic name, as etcd's
// is: the finding offers a name for its concern.
func peerURLs() []string { return nil }

func peerVersions() []string { return peerURLs() }
