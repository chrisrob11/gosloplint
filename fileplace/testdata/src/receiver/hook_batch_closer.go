package shape

// hookBatchCloser has methods, so this is its file; shape.BatchCloser is
// still at home here, because the file is named for it too.
type hookBatchCloser struct{}

func (hookBatchCloser) Close() {}

func (s shape[T]) BatchCloser() any { return hookBatchCloser{} }
