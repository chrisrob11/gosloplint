package usage

// Plus adds d to t. No fold target is an embedded file.
func (t *Totals) Plus(d Totals) { t.plus(&d) }
