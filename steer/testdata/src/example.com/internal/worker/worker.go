// Package worker is internal: no other module imports Worker, so a field
// holding it does not make it API.
package worker

type Worker interface{ Run() }

type worker struct{}

func (*worker) Run() {}

// NewWorker's one implementation takes the interface's name.
func NewWorker() Worker { return &worker{} } // want `sole-implementation: NewWorker returns the interface Worker, which only \*worker implements in this package: export the unexported worker as Worker in place of the interface Worker and return \*Worker, writing \*Worker where code names Worker, and declare the interface where a caller accepts it`

type pool struct{ w Worker }

func (p pool) start() { p.w.Run() }
