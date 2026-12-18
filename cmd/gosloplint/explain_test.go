package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestExplain(t *testing.T) {
	for _, tc := range []struct {
		args       []string
		code       int
		out, error string
	}{
		{nil, 0, "\nemptyid      report a guard on an empty ID", ""},
		{[]string{"emptyid"}, 0, "\n## How to fix\n", ""},
		{[]string{"emptyid:no-op"}, 0, "\n### `no-op`\n", ""},
		{[]string{"emptyd"}, 2, "", `gosloplint explain: no analyzer or check "emptyd"; nearest: emptyid,`},
		{[]string{"a", "b"}, 2, "", "usage: gosloplint explain [analyzer[:check]]"},
		{[]string{"-x"}, 2, "", "flag provided but not defined: -x"},
	} {
		var out, errOut bytes.Buffer
		code := runExplain(tc.args, &out, &errOut)
		if code != tc.code || !strings.Contains(out.String(), tc.out) || !strings.Contains(errOut.String(), tc.error) {
			t.Errorf("explain %q = %d,\n%s\n%s\nwant %d, %q, %q", tc.args, code, out.String(), errOut.String(), tc.code, tc.out, tc.error)
		}
	}
}
