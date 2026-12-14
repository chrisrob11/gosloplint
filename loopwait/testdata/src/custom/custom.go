package custom

type Promise struct{}

func (Promise) Await() int { return 0 }
func (Promise) Get() int   { return 0 }

type Client struct{}

func (Client) Load(k string) Promise  { return Promise{} }
func (Client) Fetch(k string) Promise { return Promise{} }

type Other struct{}

func (Other) Load(k string) Promise { return Promise{} }

// With -create=custom.Client.Load and -resolve=Await, only Client's Load
// followed by Await is a wait.
func f(c Client, o Other, ks []string) {
	for _, k := range ks {
		_ = c.Load(k).Await() // want `c.Load\(k\).Await\(\) creates a future`
		_ = c.Load(k).Get()
		_ = c.Fetch(k).Await()
		_ = o.Load(k).Await()
	}
}

var _ = f
