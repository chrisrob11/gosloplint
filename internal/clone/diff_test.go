package clone

import "testing"

// TestMiddles: two strings that substitute one word read as that word, so
// copies that say "root" where the other says "intermediate" in each of
// their messages take one parameter, not one per message.
func TestMiddles(t *testing.T) {
	for _, tc := range []struct{ a, b, want string }{
		{`"loading root key: %v"`, `"loading intermediate key: %v"`, "root\x00intermediate"},
		{`"decoding root key: %v"`, `"decoding intermediate key: %v"`, "root\x00intermediate"},
		{`"read skill: %v"`, `"read skill metadata: %v"`, "\x00metadata"},
		{`"skill not found"`, `"skill metadata not found"`, "\x00metadata"},
		{`"a"`, `"a"`, "\x00"},
	} {
		if got := middles(tc.a, tc.b); got != tc.want {
			t.Errorf("middles(%s, %s) = %q, want %q", tc.a, tc.b, got, tc.want)
		}
	}
}
