package fixture

type change struct{ path, old, new string }

type statefulRolling struct {
	Partition      int
	MaxUnavailable string
}

type daemonRolling struct {
	MaxSurge       int
	MaxUnavailable string
}

type statefulSpec struct{ Rolling *statefulRolling }

type daemonSpec struct{ Rolling *daemonRolling }

func itoa(int) string { return "" }

// statefulDiff and daemonDiff walk two specs of the same layout and
// distinct types: the same steps over a StatefulSet's and a DaemonSet's
// fields, which no one function can read without an interface per type.
func statefulDiff(oldSpec, newSpec statefulSpec) []change {
	var out []change
	var oldRU, newRU statefulRolling
	if oldSpec.Rolling != nil {
		oldRU = *oldSpec.Rolling
	}
	if newSpec.Rolling != nil {
		newRU = *newSpec.Rolling
	}
	if oldRU.MaxUnavailable != newRU.MaxUnavailable {
		out = append(out, change{"maxUnavailable", oldRU.MaxUnavailable, newRU.MaxUnavailable})
	}
	if oldSpec.Rolling == nil && newSpec.Rolling != nil {
		out = append(out, change{"rolling", "", "set"})
	} else if oldSpec.Rolling != nil && newSpec.Rolling == nil {
		out = append(out, change{"rolling", "set", ""})
	}
	return append(out, change{"partition", itoa(oldRU.Partition), itoa(newRU.Partition)})
}

func daemonDiff(oldSpec, newSpec daemonSpec) []change {
	var out []change
	var oldRU, newRU daemonRolling
	if oldSpec.Rolling != nil {
		oldRU = *oldSpec.Rolling
	}
	if newSpec.Rolling != nil {
		newRU = *newSpec.Rolling
	}
	if oldRU.MaxUnavailable != newRU.MaxUnavailable {
		out = append(out, change{"maxUnavailable", oldRU.MaxUnavailable, newRU.MaxUnavailable})
	}
	if oldSpec.Rolling == nil && newSpec.Rolling != nil {
		out = append(out, change{"rolling", "", "set"})
	} else if oldSpec.Rolling != nil && newSpec.Rolling == nil {
		out = append(out, change{"rolling", "set", ""})
	}
	return append(out, change{"maxSurge", itoa(oldRU.MaxSurge), itoa(newRU.MaxSurge)})
}
