package fixture

type intHistogram struct {
	Count, ZeroCount uint64
	Sum              float64
	Schema           int32
	Spans            []int
}

type floatHistogram struct {
	Count, ZeroCount float64
	Sum              float64
	Schema           int32
	Spans            []int
}

type iterator struct {
	cnt, zcnt   uint64
	fcnt, fzcnt float64
	sum         float64
	schema      int32
	spans       []int
}

// atInt and atFloat fill an int and a float histogram from the same
// fields: one function for both would need an interface of setters or
// generics over fields, and read worse than the two.
func (it *iterator) atInt(h *intHistogram) *intHistogram {
	if h == nil {
		h = &intHistogram{}
	}
	h.Count = it.cnt
	h.ZeroCount = it.zcnt
	h.Sum = it.sum
	h.Schema = it.schema
	h.Spans = append(h.Spans[:0], it.spans...)
	if h.Schema > 8 {
		h.Schema = 8
	}
	return h
}

func (it *iterator) atFloat(fh *floatHistogram) *floatHistogram {
	if fh == nil {
		fh = &floatHistogram{}
	}
	fh.Count = it.fcnt
	fh.ZeroCount = it.fzcnt
	fh.Sum = it.sum
	fh.Schema = it.schema
	fh.Spans = append(fh.Spans[:0], it.spans...)
	if fh.Schema > 8 {
		fh.Schema = 8
	}
	return fh
}
