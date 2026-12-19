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

// Store holds one connection open for a run, so that the checks of the run // want `length: type comment is 21 lines`
// do not each open and close their own. From beads: the usage below is
// documentation, not code left behind.
//
//	s := NewStore()
//	defer s.Close()
//	s.Check("a")
//	s.Check("b")
//	s.Check("c")
//	s.Check("d")
//	s.Check("e")
//	s.Check("f")
//	s.Check("g")
//	s.Check("h")
//	s.Check("i")
//	s.Check("j")
//	s.Check("k")
//	s.Check("l")
//	s.Check("m")
//	s.Check("n")
//	s.Check("o")
type Store struct{} // the doc above is over the type limit either way

// From prometheus: the script that wrote the fixture is kept to be read.
func repair() int {
	total := 0
	println("repair")

	// The broken index used in this test was written by this script. // want `body-why: comment in a function body is 7 lines \(4 counted: blank lines, list openings, code and drawings are not\)`
	//
	// func main() {
	// 	w := open("index")
	// 	w.Add("a")
	// 	w.Close()
	// }
	total++
	return total
}

// From larkcli: a list of the forms read is prose, though each line parses,
// and a list is in no count.
func forms() int {
	total := 0
	println("forms")

	//   - "unknown flag: --tos"
	//   - "unknown flag: --bogus=val"
	//   - "unknown shorthand flag: 'X' in -Xyz"
	//   - "unknown shorthand flag: 'Y' (in -Xyz)"
	total++
	return total
}
