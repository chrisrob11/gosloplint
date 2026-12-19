package bazel

// Store keeps rows.
type Store struct{ rows map[string]int }

func (s *Store) Get(id string) int { return count(s.rows, id) }

func (s *Store) Put(id string, n int) { s.rows[id] = n }

func (s *Store) Len() int { return len(s.rows) }

func (s *Store) Drop(id string) { delete(s.rows, id) }

// Open makes a Store.
func Open() *Store { return &Store{rows: map[string]int{}} }
