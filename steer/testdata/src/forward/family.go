package forward

// init's one call is not a second name: init cannot be called.
func init() { initDefaults() }

func initDefaults() {}

type Limiter struct{ prefix string }

type Client struct{}

func newRedisLimiter(c *Client, prefix string) *Limiter { return &Limiter{prefix: prefix} }

// NewRedisIPLimiter and NewMemoryIPLimiter are a family: the Redis one
// adapts its arguments, so the Memory one keeps the call sites symmetric.
func NewRedisIPLimiter(c *Client) *Limiter { return newRedisLimiter(c, "ip") }

func NewMemoryIPLimiter(c *Client) *Limiter { return NewMemoryLimiter(c) }

func NewMemoryLimiter(c *Client) *Limiter { return &Limiter{} }

// RenderStdout's sibling only forwards too: both are reported.
func RenderStdout(text string) string { return StyleStdout(text) } // want `alias: RenderStdout only calls StyleStdout`

func RenderStderr(text string) string { return StyleStderr(text) } // want `alias: RenderStderr only calls StyleStderr`

func StyleStdout(text string) string { return text }

func StyleStderr(text string) string { return text }
