package staletodo

// TODO: The API is not yet implemented. // want `hedge: "not yet implemented" is a TODO the code below already answers: delete it, or name what is still missing`

import "strings"

// Update applies each change, from etcd, whose file-top TODO went stale.
func Update(changes []string) string {
	var b strings.Builder
	for _, c := range changes {
		b.WriteString(c)
	}
	return b.String()
}
