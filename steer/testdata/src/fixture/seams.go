package fixture

// LogController has one implementation here and a test double embedding
// it in fixture_test.go: a seam, so NewLogController is not reported.
type LogController interface{ Log() int }

type logController struct{}

func (*logController) Log() int { return 0 }

func NewLogController() LogController { return &logController{} }

// k8s is filled by a fake in fixture_test.go, set into Discovery.client:
// it is not reported though only adapter implements it here.
type k8s interface{ Core() Shape }

type adapter struct{}

func (*adapter) Core() Shape { return Square{} }

// Discovery holds the client.
type Discovery struct{ client k8s }

func newDiscovery() Discovery { return Discovery{client: &adapter{}} }

// pipelined is an optional capability a store is asked for by type
// assertion: not reported.
type pipelined interface{ client() Shape }

type redisStore struct{}

func (redisStore) client() Shape { return Square{} }
func (redisStore) Has() bool     { return false }

type hasser interface{ Has() bool }

func probe(s hasser) Shape {
	if p, ok := s.(pipelined); ok {
		return p.client()
	}
	return nil
}
