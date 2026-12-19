package fixture

import (
	"errors"
	"fmt"
	"strings"
)

type rect struct{ w, h int }

type frames interface {
	count() int
	frame(int) ([]byte, int, rect)
	delay(int) int
}

// encode sets four variables in either branch and reads them after, one of
// them in a literal. From hugo's WebpCodec.Encode.
func encode(src, alt frames, quality int) (string, error) {
	var (
		bounds rect
		pixels []byte
		stride int
		delays []int
	)
	if src != nil {
		n := src.count()
		delays = make([]int, n)
		for i := range n {
			p, s, b := src.frame(i)
			if i == 0 {
				bounds, stride = b, s
			}
			pixels = append(pixels, p...)
			delays[i] = src.delay(i) * 10
			if d := delays[i]; d < 10 || d > 100 {
				return "", fmt.Errorf("frame %d: delay %d", i, d)
			}
		}
		fmt.Println("animated", n)
	} else if alt != nil {
		n := alt.count()
		delays = make([]int, n)
		for i := range n { // want `: move the shared statements into one function both call; pass bounds, pixels and stride in and return them, as these lines read their old values, or keep them on some path$`
			p, s, b := alt.frame(i)
			if i == 0 {
				bounds, stride = b, s
			}
			pixels = append(pixels, p...)
			delays[i] = alt.delay(i) * 10
			if d := delays[i]; d < 10 || d > 100 {
				return "", fmt.Errorf("frame %d: delay %d", i, d)
			}
		}
		quality = 100
	}
	if bounds.w == 0 {
		return "", errors.New("empty")
	}
	return fmt.Sprint(pixels, stride, quality, func() []int { return delays }()), nil
}

type notes map[string]int

func (n *notes) add(s string) {
	if *n == nil {
		*n = notes{}
	}
	(*n)[s]++
}

// rate adds to a nil map through its address, which the calls do not show.
// From prometheus' histogramRate.
func rate(xs, ys []int) (int, notes) {
	var seen notes
	total := 0
	if len(xs) > 2 {
		prev, sum := 0, 0
		for i, x := range xs {
			if x < prev {
				seen.add("reset")
				sum += prev * 2
			}
			if x > 100 || x < -i {
				seen.add("range")
				x = min(x, 100) + i
			}
			prev, sum = x, sum+i*x
		}
		fmt.Println("runs", sum, prev)
		total = sum
	}
	if len(ys) > 2 {
		prev, sum := 0, 0 // want `: move the shared statements into one function both call; return sum, which later statements of the caller read; pass a pointer to seen, which these lines change in place$`
		for i, x := range ys {
			if x < prev {
				seen.add("reset")
				sum += prev * 2
			}
			if x > 100 || x < -i {
				seen.add("range")
				x = min(x, 100) + i
			}
			prev, sum = x, sum+i*x
		}
		fmt.Println("runs", sum, prev)
		total += sum / 2
	}
	return total, seen
}

type mqConfig struct{ region, key, secret, profile string }

type dbConfig struct {
	region, key, secret, profile string
	port                         int
}

type mqClient struct {
	cfg    mqConfig
	region string
}

type dbClient struct {
	cfg    dbConfig
	region string
}

func findRegion(s string) (string, error) { return s, nil }

// options and (*dbClient).options read four fields of two receiver types
// and set one. From prometheus' LightsailDiscovery.lightsailClient.
func (d *mqClient) options() error {
	region, err := findRegion(strings.ToLower(d.cfg.region) + "/")
	if err != nil {
		return fmt.Errorf("region: %w", err)
	}
	d.region = region
	opts := []string{"region=" + region}
	if d.cfg.key != "" && d.cfg.secret != "" {
		opts = append(opts, d.cfg.key+":"+d.cfg.secret)
	}
	if d.cfg.profile != "" {
		opts = append(opts, "profile="+d.cfg.profile)
	}
	_, err = fmt.Println(strings.Join(opts, ","), len(opts))
	return err
}

func (d *dbClient) options() error {
	region, err := findRegion(strings.ToLower(d.cfg.region) + "/") // want `: move the shared statements into one function both call; the copies differ at line \d+ \(.dbClient. here, .mqClient. there for d\); take d.cfg.region, d.cfg.key, d.cfg.secret and d.cfg.profile as one struct that each caller fills, as they are fields of two types; set d.region in each caller, from a value the function returns$`
	if err != nil {
		return fmt.Errorf("region: %w", err)
	}
	d.region = region
	opts := []string{"region=" + region}
	if d.cfg.key != "" && d.cfg.secret != "" {
		opts = append(opts, d.cfg.key+":"+d.cfg.secret)
	}
	if d.cfg.profile != "" {
		opts = append(opts, "profile="+d.cfg.profile)
	}
	_, err = fmt.Println(strings.Join(opts, ","), len(opts))
	return err
}

type call struct {
	name string
	args []string
}

// sleeps and execs leave one round of the loop, or the loop: one bool
// cannot say which. From gh-aw's timesleepnocontext.
func sleeps(calls []call) (out []string) {
	for _, c := range calls {
		name := strings.TrimSpace(c.name)
		if name == "" || len(c.args) == 0 {
			continue
		}
		if strings.HasPrefix(name, "end.") && len(c.args) > 3 {
			break
		}
		if !strings.HasSuffix(name, "Context") || len(c.args) > 5 {
			continue
		}
		out = append(out, name)
	}
	return out
}

func execs(calls []call) (n int) {
	for _, c := range calls {
		name := strings.TrimSpace(c.name)
		if name == "" || len(c.args) == 0 {
			continue
		}
		if strings.HasPrefix(name, "end.") && len(c.args) > 3 {
			break
		}
		if !strings.HasSuffix(name, "Context") || len(c.args) > 5 {
			continue
		}
		n += len(name)
	}
	return n
}

// byUser and byGroup set scope, which the shared lines declare, after them.
// From pentagi's GetAgentlogs.
func byUser(c call, admin bool) (string, error) {
	if len(c.args) == 0 || strings.ContainsAny(c.name, " /") {
		fmt.Println("error binding query", c.name)
		return "", errors.New("bad query")
	}
	id := strings.ToLower(c.args[0]) + ":" + c.name
	n := len(id)*len(c.args) + strings.Count(c.name, "a") + 1
	var scope func(string) string
	if admin {
		scope = strings.ToUpper
	} else {
		scope = strings.ToLower
	}
	return scope(id) + fmt.Sprint(n), nil
}

func byGroup(c call, admin bool) (string, error) {
	if len(c.args) == 0 || strings.ContainsAny(c.name, " /") { // want `: move the shared statements into one function both call; return id and n, which later statements of the caller read; declare scope in each caller, whose later statements set it$`
		fmt.Println("error binding query", c.name)
		return "", errors.New("bad query")
	}
	id := strings.ToLower(c.args[0]) + ":" + c.name
	n := len(id)*len(c.args) + strings.Count(c.name, "a") + 1
	var scope func(string) string
	scope = strings.ToLower
	return fmt.Sprint(n, scope(id), admin), nil
}

// issueOf and epicOf read the error after the shared lines, which name it
// before the value: it still goes last. From beads' swarm status.
func issueOf(c call, find func(string) (int, error)) (string, error) {
	var err error
	id := strings.ToLower(strings.TrimSpace(c.name)) + ":" + strings.Join(c.args, ",")
	if len(id) > 64 {
		id = id[:64] + "..."
	}
	issue := len(id) + strings.Count(id, "/")*2
	issue, err = find(id + fmt.Sprint(issue, len(c.args)))
	if errors.Is(err, errMissing) {
		return "", nil
	}
	return fmt.Sprint("issue ", issue), err
}

func epicOf(c call, find func(string) (int, error)) (int, error) {
	var err error // want `: move the shared statements into one function both call; return issue and err, which later statements of the caller read$`
	id := strings.ToLower(strings.TrimSpace(c.name)) + ":" + strings.Join(c.args, ",")
	if len(id) > 64 {
		id = id[:64] + "..."
	}
	issue := len(id) + strings.Count(id, "/")*2
	issue, err = find(id + fmt.Sprint(issue, len(c.args)))
	if err != nil {
		return 0, fmt.Errorf("epic: %w", err)
	}
	return issue * 2, nil
}

var errMissing = errors.New("missing")
