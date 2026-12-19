// Package custom is analyzed with -suffixes=ref,Prefix.
package custom

func saveRef(tableRef string) error {
	if tableRef == "" { // want `guard on empty tableRef`
		return nil
	}
	return nil
}

func savePrefix(pathPrefix string) error {
	if pathPrefix == "" { // want `guard on empty pathPrefix`
		return nil
	}
	return nil
}

// Not reported: the flag replaces the default list rather than adding to it.
func saveID(userID string) error {
	if userID == "" {
		return nil
	}
	return nil
}
