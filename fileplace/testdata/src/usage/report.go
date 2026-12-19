package usage

var clock int

var _ = (*report).sum

type report struct{ n int }

func (r *report) sum() int { return shown() + clock }
