package vt

// handleDcs handles one kind of sequence, as the files beside this one do.
func (t *Terminal) handleDcs(b []byte) { t.n += len(b) }
