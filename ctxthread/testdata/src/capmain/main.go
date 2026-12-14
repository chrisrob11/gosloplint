// Package main is where a capability starts, so nothing in it is reported.
package main

import "txn"

func main() { _ = txn.Begin() }
