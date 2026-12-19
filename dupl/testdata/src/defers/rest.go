package fixture

import "fmt"

type pool struct{ open bool }

func (p *pool) acquire(name string) (*pool, error) { return &pool{open: name != ""}, nil }
func (p *pool) ping() error                        { return nil }
func (p *pool) exec(q, arg string) error           { return nil }
func (p *pool) close()                             {}

// Each acquire has its own defer, so no side of one is worth a function;
// but the lines are long, and a function taking the rest of each caller
// shares them all. From multica's backfill commands.
func backfillActivity(url string) error {
	if url == "" {
		url = "postgres://localhost:5432/app"
		fmt.Println("no url given, using", url, "instead")
	}
	db, err := (&pool{}).acquire(url)
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer db.close()
	if err := db.ping(); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}
	lock, err := db.acquire("lock")
	if err != nil {
		return fmt.Errorf("acquire lock connection: %w", err)
	}
	defer lock.close()
	if err := lock.exec("SELECT lock($1)", "backfill"); err != nil {
		return fmt.Errorf("acquire lock: %w", err)
	}
	defer func() { _ = lock.exec("SELECT unlock($1)", "backfill") }()
	fmt.Println("activity")
	return db.exec("UPDATE issue SET at = $1", url)
}

func backfillMembers(url string) error {
	if url == "" { // want `move the shared statements into one function that takes what follows them in each copy as a func, calls it last and returns its error: .defer db.close\(\). \(line 50\) runs when its function returns, so a function of these lines alone would run it before the statements that need it; pass db and url to that func, which reads what these lines set$`
		url = "postgres://localhost:5432/app"
		fmt.Println("no url given, using", url, "instead")
	}
	db, err := (&pool{}).acquire(url)
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer db.close()
	if err := db.ping(); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}
	lock, err := db.acquire("lock")
	if err != nil {
		return fmt.Errorf("acquire lock connection: %w", err)
	}
	defer lock.close()
	if err := lock.exec("SELECT lock($1)", "backfill"); err != nil {
		return fmt.Errorf("acquire lock: %w", err)
	}
	defer func() { _ = lock.exec("SELECT unlock($1)", "backfill") }()
	for range 3 {
		if err := db.exec("DELETE FROM member WHERE id = $1", url); err != nil {
			return err
		}
	}
	return nil
}

// Not reported: the deferred cleanup closes what the rest of each caller
// appends to opened, which a func handed opened would keep to itself. From
// prometheus's DB.Querier.
func queryBlocks(all []*pool, name string) (_ []*pool, err error) {
	var blocks []*pool
	for _, b := range all {
		if b.open {
			blocks = append(blocks, b)
		}
	}
	opened := make([]*pool, 0, len(blocks)+1)
	defer func() {
		if err != nil {
			for _, q := range opened {
				if cerr := q.exec("close", name); cerr != nil {
					err = fmt.Errorf("close querier during cleanup: %w", cerr)
				}
			}
		}
	}()
	first := &pool{open: len(blocks) > 0}
	if name == "" {
		first.open = true
	}
	if err := first.ping(); err != nil {
		return nil, fmt.Errorf("ping the head block: %w", err)
	}
	defer first.close()
	if first.open {
		fmt.Println("opened the head block", name)
	}
	opened = append(opened, first)
	return opened, nil
}

func queryChunks(all []*pool, name string) (_ []*pool, err error) {
	var blocks []*pool
	for _, b := range all {
		if b.open {
			blocks = append(blocks, b)
		}
	}
	opened := make([]*pool, 0, len(blocks)+1)
	defer func() {
		if err != nil {
			for _, q := range opened {
				if cerr := q.exec("close", name); cerr != nil {
					err = fmt.Errorf("close querier during cleanup: %w", cerr)
				}
			}
		}
	}()
	first := &pool{open: len(blocks) > 0}
	if name == "" {
		first.open = true
	}
	if err := first.ping(); err != nil {
		return nil, fmt.Errorf("ping the head block: %w", err)
	}
	defer first.close()
	if first.open {
		fmt.Println("opened the head block", name)
	}
	for _, b := range blocks {
		opened = append(opened, b, first)
	}
	return opened, nil
}
