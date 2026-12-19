// Package prose holds comments over their limits by their lines alone, whose
// prose is within them, and one whose asides are too many.
package prose

// Walk calls fn for each row. A caller reads the rows in a loop:
//
//	for r := range Walk(rows) {
//		use(r)
//	}
//
// and stops when:
//
//   - it has read enough,
//   - or fn says so.
//
// Rows are read once.
func Walk() {}

// Draw shows the parts:
//
//	+---+
//	| a |
//	+---+
//	| b |
//	+---+
//
// a above b.
func Draw() {}

// List names every form it reads, more of them than its limit leaves room // want `length: func comment is 19 lines \(11 counted: blank lines, list openings, code and drawings are not\), limit 8`
// for, so the list belongs in a doc page.
//
//   - form 1
//   - form 2
//   - form 3
//   - form 4
//   - form 5
//   - form 6
//   - form 7
//   - form 8
//   - form 9
//   - form 10
//   - form 11
//   - form 12
//   - form 13
//   - form 14
//   - form 15
//   - form 16
func List() {}

// Step opens with its number, which makes no list of it.
func Step(rows []int) int {
	n := len(rows)

	// 2. Count the rows again, as the first count ran before the sweep and // want `body-why: comment in a function body is 4 lines, limit 3`
	//    may hold rows it took.
	//    line 3
	//    line 4
	m := len(rows)
	n += m
	return n
}
