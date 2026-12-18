package cache // want package:`sentinels \[\] built \["shard is offline"\]`

import "fmt"

// Get builds the text example.com/store builds too: a match of it names
// no one producer.
func Get(shard string) error { return fmt.Errorf("shard is offline: %s", shard) }
