package tiny

// meter is the second caller of clamp.
type meter int

func (m meter) read() int { return clamp(int(m)) }
