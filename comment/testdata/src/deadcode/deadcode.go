package deadcode

type sample struct {
	name string
	next func(v float64, i int) float64
}

// samples feeds the benchmark. From prometheus: the cases left out are
// commented-out code, which git keeps.
var samples = []sample{
	{
		name: "v=const",
		next: func(v float64, _ int) float64 { return v },
	},
	// We are not interested in float compression we're not changing it. // want `dead-code: comment is 10 lines, 9 of them commented-out Go code: delete the code \(git keeps it\), or restore it if it should run`
	// {
	// 	// Varying from -50 to +50 in 100 discrete steps.
	// 	name: "v=rand-steps",
	// 	next: func(v float64, i int) float64 { return v + float64(i) - 50 },
	// },
	// {
	// 	name: "v=rand0-1",
	// 	next: func(v float64, i int) float64 { return v + float64(i)/100.0 },
	// },
}

func run(s []sample) float64 {
	total := 0.0
	// for _, x := range s { // want `dead-code: comment is 7 lines, 4 of them commented-out Go code`
	// 	total += x.next(total, 0)
	// 	println(x.name)
	// }
	// The total starts at zero: an empty run sums to nothing, which the
	// caller reads as no samples at all, and the benchmark reports that as
	// a skipped case rather than a failure, so no case is lost.
	return total
}
