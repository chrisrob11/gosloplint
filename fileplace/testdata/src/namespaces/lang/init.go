package lang

const name = "lang"

// init registers the package's namespace, as each sibling does in its own
// init.go.
func init() { register(name) }
