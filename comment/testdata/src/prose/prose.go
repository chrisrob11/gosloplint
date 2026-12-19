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

// Syntax:
//
//	trust_pool http [<endpoints...>] {
//	    endpoints  <endpoints...>
//	    tls        <tls_config>
//	}
//
// tls_config:
//
//	ca <ca_module>
//	insecure_skip_verify
//	handshake_timeout <duration>
//	server_name <name>
//	renegotiation <never|once|freely>
//
// The module follows the syntax of the one it names.
//
// From caddy: a doc that is a syntax, with next to no prose, is not counted.
func unmarshal() {}

var timelines = []int{
	// From prometheus: a timeline is a drawing.
	// ts (in minutes)         0       10       20       30       40
	// Query Interval          [-----------------------------------]
	// Chunk 0:                                  [--------] (5 samples)
	// Chunk 1: Current Head                          [-------] (2 samples)
	// Chunk 1 (mmapped)                     [--------------] (5 samples)
	// Output Graphically                        [-------]  (8 samples)
	1,
	// Has the cases of
	// 1.  |---|        (partial overlap)
	//        |---|
	// 2.       |---|   (no gap but no overlap as well)
	//     |---|
	// 3.  |---|        (complete overlap)
	//     |---|
	2,
}

type drift struct {
	// kind says what is off: // want `field: field comment is 10 lines \(\d counted: .*\), limit 4`
	//   "unwired"  the model is ours but the config no longer sends it
	//              through the gateway at all;
	//   "outside"  the config is right, but something beyond it that
	//              setting it again cannot change takes the requests;
	//   "replaced" a model we set was replaced by the agent's own;
	//   "bypassed" the config is right, yet the agent was used since
	//              and nothing of it reached the gateway;
	//   "proxied"  the config is right, but the agent sends its requests
	//              through a proxy that does not pass them on.
	kind string
}
