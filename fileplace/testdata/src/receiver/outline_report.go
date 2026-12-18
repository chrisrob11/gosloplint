package shape

// outline_report.go is outlineReport's file, a type with methods, but the
// methods of shape below each name something of it, so a reader looking
// for them looks here.
type outlineReport struct{ fates []keyFate }

func (r outlineReport) count() int { return len(r.fates) }

// keyFate is declared here, without methods.
type keyFate struct{ key string }

// fate returns keyFate, a type this file declares: it belongs beside it.
func (s shape[T]) fate(key string) keyFate { return keyFate{key: key} }

// fates takes a []keyFate: its signature names a type of this file.
func (s shape[T]) fates(in []keyFate) int { return len(in) }

// outlineCopy holds outline, a word of the file's name, as
// Daemon.verbTMLPatch does in tml_surface.go.
func (s shape[T]) outlineCopy() int { return 0 }

// attachOutlineReport spells the whole stem, outlinereport, as a run of its
// words.
func (s shape[T]) attachOutlineReport() int { return 0 }

// scale names nothing of this file: neither outlineReport nor keyFate,
// nor outline or report.
func (s shape[T]) scale() int { return 0 } // want `receiver: method shape.scale is outside shape.go, the file that declares shape, in outline_report.go, the file of outlineReport; neither its name nor its signature names a type or a word of outline_report.go`
