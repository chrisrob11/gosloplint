package vt

// handleCsi handles one kind of sequence, as the files beside this one do.
func (t *Terminal) handleCsi(b []byte) { t.n += len(b) }
