package vt

// handleOsc handles one kind of sequence, as the files beside this one do.
func (t *Terminal) handleOsc(b []byte) { t.n += len(b) }
