package shape

// deltaStream is one stream of deltas.
type deltaStream struct{ n int }

func (d *deltaStream) handle() { d.n++ }

// DeltaSecrets holds delta, a word deltastream.go runs together with
// stream: the file's name is its concern.
func (s shape[T]) DeltaSecrets() int { return 0 }
