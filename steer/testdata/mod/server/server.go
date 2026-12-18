package server

import (
	"example.com/mod/remote"
	"example.com/mod/tools"
)

// client is implemented by taskClient here and by remote.Client, which
// connect returns as one: not reported.
type client interface {
	Tools() tools.Lister
	Close() error
}

type taskClient struct{}

func (*taskClient) Tools() tools.Lister { return nil }
func (*taskClient) Close() error        { return nil }

func connect(isRemote bool) (client, error) {
	if isRemote {
		return remote.New()
	}
	return &taskClient{}, nil
}

// peer has one implementation anywhere: reported.
type peer interface { // want `returns-interface: interface peer has one implementation in this package, \*tcpPeer`
	Peers() tools.Lister
}

type tcpPeer struct{}

func (*tcpPeer) Peers() tools.Lister { return nil }
