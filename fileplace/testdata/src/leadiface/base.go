package leadiface // want `grabbag: base.go has a grab-bag name: rename it tool.go, for the interface it declares, Tool; a declaration that is not about Tool goes to the file of the code that uses it`

// Tool is what the package is for. From picoclaw: the file that declares it
// is not folded into the one of the type its methods return.
type Tool interface {
	Name() string
	Run() *Result
}

// Schema describes a tool.
func Schema(t Tool) map[string]any { return map[string]any{"name": t.Name()} }
