package usage

func shown() int { return smaller() + smallest() }

type view struct{ n int }

var _ = view{}
