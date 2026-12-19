package tiny

import "image"

// register.go holds one registration: a build leaves the file out, or tags
// it, to drop what it registers, so its being a file of its own is the
// point.
func init() {
	image.RegisterFormat("tiny", "TINY", nil, nil)
}
