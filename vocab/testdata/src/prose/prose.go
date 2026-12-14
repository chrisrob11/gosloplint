// Package prose is analyzed with -scope=literals,comments and the words of
// TestScopeAndReplacements. Its want comments spell the banned words with a
// dot, so that they are not themselves comments holding one.
package prose

import (
	"fmt"
	"unicode/utf8" // an import path names a package, not text
)

// want +1 `comment contains the banned word "t.nant"`
// Row maps a tenant to its table.
type Row struct {
	Tenant string `json:"tenant_id"` // want `string literal contains the banned word "t.nant"`
}

//go:generate echo tenant
//gosloplint:ignore vocab directives are not text, so this one is not read either

func f() {
	fmt.Println("the legacy client is gone")        // want `string literal contains the retired word "legac. client": use modern client`
	fmt.Println(`tableID`, "identity", 'x', "lgcy") // want `string literal contains the retired word "T.bleID": use RelationID`
	/* a TENANT in a block comment */ // want `comment contains the banned word "t.nant"`
}

var _ = f
var _ = utf8.RuneLen
