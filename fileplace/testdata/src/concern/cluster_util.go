package concern // want `grabbag: cluster_util.go has a grab-bag name: rename it for its concern \(peer.go, say\); a declaration that is not part of it goes to the file of the code that uses it`

// cluster_util.go is cohesive peer code under a generic name, as etcd's
// is: the finding offers a name for its concern.
func peerURLs() []string { return nil }

func peerVersions() []string { return peerURLs() }
