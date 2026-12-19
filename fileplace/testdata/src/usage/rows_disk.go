package usage

// Not reported: the package embeds this file, so moving its code changes
// the text the cache key is made of.
func rowKey(t Totals) int { return limit(t.n) }
