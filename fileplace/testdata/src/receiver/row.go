package shape

// row is data with no methods, as a table's row struct is: methods of shape
// that read and write rows may sit beside it.
type row struct{ id int }

func (s shape[T]) load(id int) int { return id }
