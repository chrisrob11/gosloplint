package shape

// model is one entry of the catalog.
type model struct{ slug string }

// Models lists the models, through catalogRequest.
func (s shape[T]) Models() ([]model, error) { return nil, s.catalogRequest() }
