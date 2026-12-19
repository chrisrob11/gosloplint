// From hugo's fork script: a maintenance checklist opening main is the
// command's documentation, which belongs in the package doc.
package main

import "fmt"

func fork(string) {}

func main() {
	/*
		The upgrade here is mostly automatic, but:

		* testenv.go is a stub and is never overwritten; stub new helpers by hand.
		* Some replacements match exact upstream source; if upstream drifts, update them.
		* Some test code depends on internals we do not fork; stub those out.
		* Only the execution part is patched, so check its history for changes.
		// want `body-doc: comment in a function body is 8 lines \(5 counted: blank lines, list openings, code and drawings are not\), limit 3: it opens main: a command's documentation belongs in its package doc, or in the doc of the file it is about; move it there and keep main for code, or exempt` */
	fmt.Println("Forking ...")
	defer fmt.Println("Done ...")

	fork("text")
	fork("html")
}
