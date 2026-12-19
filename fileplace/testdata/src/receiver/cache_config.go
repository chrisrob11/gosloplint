package shape

// cache_config.go is cacheConfig's file, and holds a group of shape's
// getters too: moving one would split the group, and the group is shape's
// concern here.
type cacheConfig struct{ dirs map[string]string }

func (c cacheConfig) dir(name string) string { return c.dirs[name] }

func (s shape[T]) imageStore() string  { return "images" }
func (s shape[T]) moduleStore() string { return "modules" }
func (s shape[T]) miscStore() string   { return "misc" }
