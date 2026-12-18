package shape

// perimeter.go is perimeter's file, a type with methods of its own, so
// shape's edge, which names no perimeter, does not belong here.
type perimeter int

func (p perimeter) double() perimeter { return 2 * p }

func (s *shape[T]) edge() int { return 0 } // want `receiver: method shape.edge is outside shape.go, the file that declares shape, in perimeter.go, the file of perimeter; neither its name nor its signature names a type or a word of perimeter.go \(its files hold \d+ lines, at most 1500, so no concern files\): move it into shape.go`

// A method of shape that names perimeter, in its name or its signature,
// serves perimeter, as DB.ListTasks in tasks.go serves Task: the file tells
// a reader where to look for it.
func (s *shape[T]) Perimeters() int { return 0 }

func (s *shape[T]) grow(by perimeter) { _ = by }
