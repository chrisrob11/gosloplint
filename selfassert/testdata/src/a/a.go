package a

func Join(a, b string) string { return a + b }

func familyOf(root string, s string) map[string]string {
	return map[string]string{"cq": root + s}
}

func encode(s string) string       { return s }
func decode(s string) string       { return s }
func recordPrefix(s string) string { return "R/" + s }
func normalize(string) string      { return "x" }
func fillA(map[string]int)         {}
func fillB(map[string]int)         {}
func fill(*string)                 {}
func newID() string                { return "" }
func checksum(string) string       { return "" }
func rewrite(string)               {}

// Transport is handed out once and cached.
type Transport struct{}

var shared = &Transport{}

// Shared returns the cached Transport.
func Shared() *Transport { return shared }

// Config is a value a test reads fields of.
type Config struct {
	Name   string
	Fields map[string]string
}

// Hash digests a Config.
func (c Config) Hash() string { return c.Name }

// Not reported: a self-comparison outside a test file is a different defect.
func same(x int) bool { return x == x }

var _ = same
