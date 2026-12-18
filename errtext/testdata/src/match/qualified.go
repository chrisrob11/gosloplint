package match

import (
	"strings"

	"example.com/cache"
	st "example.com/store"
)

// An imported sentinel is named as this file imports its package.
func aliased(err error) bool {
	return err.Error() == "store: record is locked by another writer" // want `st.ErrLocked carries this message; match it with errors.Is\(err, st.ErrLocked\)`
}

var _ = st.Renew

// Two packages of the module build this text: it names no one producer.
func offline(err error) int {
	return strings.Index(err.Error(), "shard is offline") // want `the text of err matched by strings.Index: no sentinel`
}

var _ = cache.Get
