package vt

// handleEsc handles one kind of sequence, as the files beside this one do.
func (t *Terminal) handleEsc(b []byte) { t.n += len(b) }
