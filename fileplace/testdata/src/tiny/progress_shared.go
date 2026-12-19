package tiny

// progress_shared.go is shared by progress_native.go (!js) and a wasm
// variant: folding it into one of them breaks the other. Not reported.
func spinnerFrames() []string { return []string{"-", "\\"} }
