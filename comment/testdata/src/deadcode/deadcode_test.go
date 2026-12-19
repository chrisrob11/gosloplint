package deadcode

import "testing"

func TestLive(t *testing.T) {
	if run(nil) != 0 {
		t.Fatal("total")
	}
}

// From gh-aw: a commented-out test with blank lines in its body is one
// block, and deleting the part between two blanks would leave the rest.

// func TestParse(t *testing.T) { // want `dead-code: comment is 21 lines \(lines 14-16, 18-21, 23-36, one block\), 21 of them commented-out Go code: delete the code \(git keeps it\)`
// 	text := "a b"
// 	if text == "" { t.Fatal("text") }

// 	got := parse(text)
// 	if len(got) != 2 {
// 		t.Fatal(got)
// 	}

// 	t.Log(text, 0)
// 	t.Log(text, 1)
// 	t.Log(text, 2)
// 	t.Log(text, 3)
// 	t.Log(text, 4)
// 	t.Log(text, 5)
// 	t.Log(text, 6)
// 	t.Log(text, 7)
// 	t.Log(text, 8)
// 	t.Log(text, 9)
// 	t.Log(text, 10)
// 	t.Log(text, 11)
// 	t.Log(text, 12)
// }

type row struct {
	name string
	n    int
}

// From prometheus: a case left out because the code fails it is the one
// record of the failure.
var rows = []row{
	{name: "a", n: 1},
	// TODO: the current implementation suffers this // want `dead-code: comment is 5 lines, 4 of them commented-out Go code: it records a case the code fails: restore it as a test that calls t.Skip naming the issue that tracks the failure, so the case is compiled and found again; delete it if the failure is fixed`
	// {
	// 	name: "cut after a torn page",
	// 	n:    2,
	// },
}
