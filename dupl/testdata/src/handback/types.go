package fixture

import (
	"errors"
	"fmt"
	"strings"
)

type closeRequest struct {
	id, reason string
}

type updateRequest struct {
	id, title string
}

func decode(body string, v any) error {
	_, err := fmt.Sscan(body, v)
	return err
}

// closeIssue and updateIssue decode two types and read a field of each,
// which no type parameter can. From gastown's handleIssueClose.
func closeIssue(w *strings.Builder, body string) {
	var req closeRequest
	if err := decode(body, &req); err != nil {
		fmt.Fprintln(w, "bad request", err, 400)
		return
	}
	if req.id == "" || strings.ContainsAny(req.id, " /") {
		fmt.Fprintln(w, "bad id", req.id, 400)
		return
	}
	fmt.Fprintln(w, "closed", req.id, req.reason)
}

func updateIssue(w *strings.Builder, body string) {
	var req updateRequest
	if err := decode(body, &req); err != nil {
		fmt.Fprintln(w, "bad request", err, 400)
		return
	}
	if req.id == "" || strings.ContainsAny(req.id, " /") {
		fmt.Fprintln(w, "bad id", req.id, 400)
		return
	}
	w.WriteString(req.title)
}

const (
	maxLive = 5
	maxGone = 50
)

type row struct {
	actor, action string
	details       []byte
}

type logRow struct {
	actor, action string
	details       []byte
	at            int
}

// live and gone read one field of two row types, against two limits. From
// multica's ListProjectActivity.
func live(rows []row, w *strings.Builder) int {
	n := 0
	for i, r := range rows {
		if len(r.details) > maxLive*i || i > 100 {
			fmt.Fprintln(w, "skipped", i, "of", len(rows))
			continue
		}
		fmt.Fprintln(w, strings.ToUpper(string(r.details)), i+1)
		n += i * 2
	}
	fmt.Fprintln(w, "listed", n, "of", len(rows))
	fmt.Fprintln(w, "total", n*2)
	if n > len(rows)*3 && w.Len() > 1000 {
		w.Reset()
		fmt.Fprintln(w, "too many", n, "of", len(rows))
	}
	return n
}

func gone(rows []logRow, w *strings.Builder) int {
	n := 0 // want `; the copies differ at line \d+ \(.logRow. here, .row. there for r\) and line \d+ \(.maxGone. here, .maxLive. there\): take each as a parameter \(a type as a type parameter\); no type parameter can read r.details, so pass a func that returns it, or share only the lines after it is read and pass its value$`
	for i, r := range rows {
		if len(r.details) > maxGone*i || i > 100 {
			fmt.Fprintln(w, "skipped", i, "of", len(rows))
			continue
		}
		fmt.Fprintln(w, strings.ToUpper(string(r.details)), i+1)
		n += i * 2
	}
	fmt.Fprintln(w, "listed", n, "of", len(rows))
	fmt.Fprintln(w, "total", n*2)
	if n > len(rows)*3 && w.Len() > 1000 {
		w.Reset()
		fmt.Fprintln(w, "too many", n, "of", len(rows))
	}
	return n
}

// walkList and walkMap range over a slice and a map: no function ranges
// over both. From beads' walkJSONStrings.
func walkList(vs []string, fn func(string) error) ([]string, error) {
	var out []string
	changed := false
	for k, v := range vs {
		s := strings.TrimSpace(v)
		if err := fn(s); err != nil {
			return nil, fmt.Errorf("walk %v: %w", k, err)
		}
		changed = changed || s != v
		out = append(out, s)
	}
	if !changed {
		return nil, nil
	}
	return out, nil
}

func walkMap(vs map[string]string, fn func(string) error) ([]string, error) {
	var out []string
	changed := false
	for k, v := range vs {
		s := strings.TrimSpace(v)
		if err := fn(s); err != nil {
			return nil, fmt.Errorf("walk %v: %w", k, err)
		}
		changed = changed || s != v
		out = append(out, s)
	}
	if !changed {
		return nil, nil
	}
	return out, nil
}

// session and monitor differ in one word of a composite literal of one
// type and in strings that spell it. From gastown's runCrewAt.
func session(name string, n int) string {
	addr := strings.ToLower(name) + "/crew"
	b := call{name: "start", args: []string{addr, "human"}}
	if n > 1 && len(addr) > n {
		b.args = append(b.args, fmt.Sprint(n+1))
	}
	fmt.Println("for refinery", addr, b)
	fmt.Println("the refinery", n)
	return strings.Join(b.args, ",")
}

func monitor(name string, n int) string {
	addr := strings.ToLower(name) + "/crew" // want `; the copies differ at line \d+ \(.call{name: "restart".* here, .call{name: "start".* there\) and line \d+ \(."for witness". here, ."for refinery". there\) \(another string the same way\): take each as a parameter \(a field of a value these lines make, or a value built from one, as a func\)$`
	b := call{name: "restart", args: []string{addr, "human"}}
	if n > 1 && len(addr) > n {
		b.args = append(b.args, fmt.Sprint(n+1))
	}
	fmt.Println("for witness", addr, b)
	fmt.Println("the witness", n)
	return strings.Join(b.args, ",")
}

type bits struct {
	valid  uint8
	buffer uint64
}

// fast must be kept small and a leaf in order to help the compiler inline
// it. From prometheus' readXOR2ControlFast.
func (b *bits) fast() (uint8, bool) {
	top := uint8((b.buffer >> (b.valid - 4)) & 0xf)
	if top < 8 {
		b.valid--
		return 0, true
	}
	if top < 12 {
		b.valid -= 2
		return 1, true
	}
	b.valid -= 4
	return 3, top == 14
}

func (b *bits) slow() (uint8, bool) {
	if b.valid < 4 {
		return 0, false
	}
	top := uint8((b.buffer >> (b.valid - 4)) & 0xf)
	if top < 8 {
		b.valid--
		return 0, true
	}
	if top < 12 {
		b.valid -= 2
		return 1, true
	}
	b.valid -= 4
	return 3, top == 14
}

type limits struct{ ttl, delay int }

type issuer struct{ opts *limits }

// setTTL and setDelay allocate what they set a field of: no caller has the
// field's address before. From caddy's ZeroSSLIssuer.UnmarshalCaddyfile.
func (s *issuer) setTTL(args []string) (int, error) {
	if len(args) == 0 {
		return 0, fmt.Errorf("no argument after %q", "ttl")
	}
	n, err := fmt.Sscan(args[0])
	if err != nil {
		return 1, fmt.Errorf("invalid duration %s: %w", args[0], err)
	}
	if s.opts == nil {
		s.opts = new(limits)
	}
	s.opts.ttl = n * len(args)
	return len(args), nil
}

func (s *issuer) setDelay(args []string) (int, error) {
	if len(args) == 0 { // want `: move the shared statements into one function both call; the copies differ at line \d+ \(.delay. here, .ttl. there\): take each as a parameter \(a field of a value these lines make, or a value built from one, as a func\)$`
		return 0, fmt.Errorf("no argument after %q", "ttl")
	}
	n, err := fmt.Sscan(args[0])
	if err != nil {
		return 2, fmt.Errorf("invalid duration %s: %w", args[0], err)
	}
	if s.opts == nil {
		s.opts = new(limits)
	}
	s.opts.delay = n * len(args)
	return 2 * len(args), nil
}

type ollama struct {
	buf    []byte
	status int
	lines  int
}

func (o *ollama) line(s string) { o.lines += len(s) }

type interactions struct {
	buf    []byte
	status int
	last   string
}

func (x *interactions) line(s string) { x.last = s }

// Write keeps the rest of a line in the writer, which line may read: the
// field has to be set where the loop sets it. From magpie's ollamaWriter.
func (o *ollama) Write(p []byte) (int, error) {
	o.buf = append(o.buf, p...)
	if o.status >= 300 {
		return len(p), nil
	}
	for {
		i := strings.IndexByte(string(o.buf), '\n')
		if i < 0 {
			break
		}
		line := strings.TrimRight(string(o.buf[:i]), "\r")
		o.buf = o.buf[i+1:]
		o.line(line)
	}
	return len(p), nil
}

func (x *interactions) Write(p []byte) (int, error) {
	x.buf = append(x.buf, p...) // want `; the copies differ at line \d+ \(.interactions. here, .ollama. there for x\) and line \d+ \(.interactions.line. here, .ollama.line. there\): take each as a parameter \(a call as a func\); move x.buf and x.status into a struct that both types embed, and make the function its method: it sets fields of two types$`
	if x.status >= 300 {
		return len(p), nil
	}
	for {
		i := strings.IndexByte(string(x.buf), '\n')
		if i < 0 {
			break
		}
		line := strings.TrimRight(string(x.buf[:i]), "\r")
		x.buf = x.buf[i+1:]
		x.line(line)
	}
	return len(p), nil
}

// getRequest and putRequest refuse a body alike, each with its own zero
// request, which the caller writes: a bool says to. From beads' httpapi.
type getRequest struct{ ids []string }

type putRequest struct{ keys map[string]int }

func readGet(c call, known []string, refuse func(string)) (getRequest, bool) {
	var unknown []string
	for _, name := range c.args {
		if !strings.Contains(c.name, name) && len(name) < len(known) {
			unknown = append(unknown, name)
		}
	}
	if len(unknown) > 0 {
		if len(unknown) > 3 {
			unknown = append(unknown[:3], fmt.Sprintf("%d more", len(unknown)-3))
		}
		refuse("this body carries " + strings.Join(unknown, ", ") + " and nothing else")
		return getRequest{}, false
	}
	return getRequest{ids: known}, true
}

func readPut(c call, known []string, refuse func(string)) (putRequest, bool) {
	var unknown []string // want `: move the shared statements into one function both call; the return at line \d+ must still end each caller, so return a bool each caller checks$`
	for _, name := range c.args {
		if !strings.Contains(c.name, name) && len(name) < len(known) {
			unknown = append(unknown, name)
		}
	}
	if len(unknown) > 0 {
		if len(unknown) > 3 {
			unknown = append(unknown[:3], fmt.Sprintf("%d more", len(unknown)-3))
		}
		refuse("this body carries " + strings.Join(unknown, ", ") + " and nothing else")
		return putRequest{}, false
	}
	keys := map[string]int{}
	for i, k := range known {
		keys[k] = i
	}
	return putRequest{keys: keys}, true
}

// openAt and openIn differ in whose Open they call. From artex' real_dir.
type store struct{ dirs map[string]int }

func (s store) Open(name string) (int, error) { return s.dirs[name], nil }

type view struct{ names []string }

func (v view) Open(name string) (int, error) { return len(v.names) + len(name), nil }

func openAt(s store, name string, want int) (int, error) {
	if want < 0 || strings.ContainsAny(name, "/:") {
		return 0, fmt.Errorf("%s is not a directory (%d)", name, want)
	}
	got, err := s.Open(strings.TrimSpace(name))
	if err != nil {
		return 0, fmt.Errorf("open %s: %w", name, err)
	}
	if got != want {
		return 0, fmt.Errorf("%s changed while it was opened", name)
	}
	return got * 2, nil
}

func openIn(v view, name string, want int) (int, error) {
	if want < 0 || strings.ContainsAny(name, "/:") { // want `, but for one call, view.Open here and store.Open there: check that each copy calls the one it needs`
		return 0, fmt.Errorf("%s is not a directory (%d)", name, want)
	}
	got, err := v.Open(strings.TrimSpace(name))
	if err != nil {
		return 0, fmt.Errorf("open %s: %w", name, err)
	}
	if got != want {
		return 0, fmt.Errorf("%s changed while it was opened", name)
	}
	return got * 2, nil
}

// hackTools and careTools list different tools, deep in one long literal:
// the literal is what differs, not its first other name. From pentagi.
type toolbox struct {
	user, flow, task string
	names            []string
	handlers         map[string]func(string) string
}

func hackTools(c call, env func(string) string) (*toolbox, error) {
	box := &toolbox{
		user: env("USER"), flow: env("FLOW"), task: env("TASK"),
		names:    []string{"hack", "advice", "coder"},
		handlers: map[string]func(string) string{"hack": strings.ToUpper, "advice": env},
	}
	for _, a := range c.args {
		if f, ok := box.handlers[a]; ok && !strings.HasPrefix(a, "-") {
			box.names = append(box.names, f(strings.TrimSpace(a)))
		}
	}
	if len(box.names) == 0 || len(box.names) > 20 && box.user == "" {
		return nil, fmt.Errorf("%s: %d tools", c.name, len(box.names))
	}
	return box, nil
}

func careTools(c call, env func(string) string) (*toolbox, error) {
	box := &toolbox{ // want `each copy builds its own .toolbox\{...\}., to pass whole\): take each as a parameter$`
		user: env("USER"), flow: env("FLOW"), task: env("TASK"),
		names:    []string{"care", "advice"},
		handlers: map[string]func(string) string{"care": strings.ToLower, "advice": env},
	}
	for _, a := range c.args {
		if f, ok := box.handlers[a]; ok && !strings.HasPrefix(a, "-") {
			box.names = append(box.names, f(strings.TrimSpace(a)))
		}
	}
	if len(box.names) == 0 || len(box.names) > 20 && box.user == "" {
		return nil, fmt.Errorf("%s: %d tools", c.name, len(box.names))
	}
	return box, nil
}

// listInput and readyInput fill the same filter fields, then one each of its
// own, which the message does not move. From beads' ready_input.go.
type listInput struct {
	any, exclude []string
	pattern      string
	title        string
}

type readyInput struct {
	any, exclude []string
	pattern      string
	kind         string
}

func gatherList(c call, get func(string) string) (listInput, error) {
	var in listInput
	if len(c.args) > 3 {
		return in, errors.New("too many")
	}
	in.any = strings.Split(get("label-any"), ",")
	in.exclude = strings.Split(get("exclude-label"), ",")
	in.pattern = strings.TrimSpace(get("label-pattern"))
	if in.pattern == "" && len(in.any)+len(in.exclude) > len(c.args) {
		return in, fmt.Errorf("%s: no pattern", c.name)
	}
	in.title = strings.TrimSpace(get("title"))
	return in, nil
}

func gatherReady(c call, get func(string) string) (readyInput, error) {
	var in readyInput
	if c.name == "ready" {
		in.kind = "task"
	}
	in.any = strings.Split(get("label-any"), ",") // want `function both call; the copies differ at line \d+ \(.readyInput. here, .listInput. there for in\), line \d+ \(.kind. here, .title. there\) and line \d+ \(."kind". here, ."title". there\): take each as a parameter \(a field these lines set by pointer\); move in.any, in.exclude and in.pattern into a struct that both types embed, and make the function its method: it sets fields of two types$`
	in.exclude = strings.Split(get("exclude-label"), ",")
	in.pattern = strings.TrimSpace(get("label-pattern"))
	if in.pattern == "" && len(in.any)+len(in.exclude) > len(c.args) {
		return in, fmt.Errorf("%s: no pattern", c.name)
	}
	in.kind = strings.TrimSpace(get("kind"))
	return in, nil
}

// removeUser holds the one step addUser holds twice, its ends apart: each
// pair is a copy of that step, not of what lies between. From pentagi's
// assistants.go.
func removeUser(c call, find func(string, int) error) int {
	if err := find(strings.ToLower(c.name), 1); err != nil {
		fmt.Println("error getting user by id", c.name, strings.Join(c.args, " "))
		if errors.Is(err, errMissing) {
			fmt.Println("user", c.name, "not found", err)
		} else {
			fmt.Println("internal", err)
		}
		return 404
	}
	return 200
}

func addUser(c call, find func(string, int) error) int {
	if err := find(strings.ToLower(c.name), 2); err != nil { // want `lines 476-484 duplicate lines 463-471 of types.go \(removeUser\)`
		fmt.Println("error getting group by id", c.name, strings.Join(c.args, " "))
		if errors.Is(err, errMissing) {
			fmt.Println("user", c.name, "not found", err)
		} else {
			fmt.Println("internal", err)
		}
		return 404
	}
	n := 0
	for _, a := range c.args {
		n += len(a)
	}
	if n > 100 {
		return 413
	}
	if err := find(strings.ToLower(c.name), 3); err != nil {
		fmt.Println("error getting team by id", c.name, strings.Join(c.args, " "))
		if errors.Is(err, errMissing) {
			fmt.Println("user", c.name, "not found", err)
		} else {
			fmt.Println("internal", err)
		}
		return 404
	}
	return 201
}

// appendPut and appendRevoke test a response for nil and read a field of it:
// a caller that read the field first would panic. From etcd's history.go.
type header struct{ revision, member int64 }

type putResponse struct{ header *header }

type revokeResponse struct{ header *header }

func appendPut(c call, resp *putResponse, record func(string, int64, int64)) {
	name := strings.ToLower(strings.TrimSpace(c.name)) + ":" + strings.Join(c.args, ",")
	if len(name) > 64 {
		name = name[:64] + fmt.Sprint(len(name))
	}
	var revision, member int64
	if resp != nil && resp.header != nil {
		revision = resp.header.revision
		member = resp.header.member
	}
	record("put "+name, revision, member)
	record("put "+name+" again", revision+1, member)
}

func appendRevoke(c call, resp *revokeResponse, record func(string, int64, int64)) {
	name := strings.ToLower(strings.TrimSpace(c.name)) + ":" + strings.Join(c.args, ",") // want `; pass the values of resp.header, as no type parameter can read a field; test resp for nil in each caller and pass the answer, reading its fields only where it is not nil$`
	if len(name) > 64 {
		name = name[:64] + fmt.Sprint(len(name))
	}
	var revision, member int64
	if resp != nil && resp.header != nil {
		revision = resp.header.revision
		member = resp.header.member
	}
	record("revoke "+name, revision, member)
	record("revoke "+name+" again", revision+1, member)
}

// sendMessage and sendTyping make the response they test, of two types.
// From picoclaw's weixin media.go.
func sendMessage(c call, post func(string) (*putResponse, error), log func(string, any)) error {
	resp, err := post(strings.ToLower(c.name))
	if err != nil {
		return fmt.Errorf("send %s: %w", c.name, err)
	}
	if resp == nil {
		return fmt.Errorf("send %s: no response", c.name)
	}
	log("sent "+c.name, resp)
	for i, a := range c.args {
		log(fmt.Sprint("arg ", i, " of ", len(c.args)), strings.TrimSpace(a))
	}
	if len(c.args) == 0 {
		log("no args", nil)
	}
	log("done", len(c.args))
	return nil
}

func sendTyping(c call, post func(string) (*revokeResponse, error), log func(string, any)) error {
	resp, err := post(strings.ToLower(c.name)) // want `; take resp as a pointer to the type parameter \(\*T\), not as a T or an interface, so that its nil test still works$`
	if err != nil {
		return fmt.Errorf("send %s: %w", c.name, err)
	}
	if resp == nil {
		return fmt.Errorf("send %s: no response", c.name)
	}
	log("sent "+c.name, resp)
	for i, a := range c.args {
		log(fmt.Sprint("arg ", i, " of ", len(c.args)), strings.TrimSpace(a))
	}
	if len(c.args) == 0 {
		log("no args", nil)
	}
	log("done", len(c.args))
	return nil
}

// postMessage and postTyping read fields that both responses embed, which a
// generic function of the two cannot: it takes the embedded struct. From
// picoclaw's weixin media.go.
type status struct {
	ret, code int
	text      string
}

type messageStatus struct{ status }

type typingStatus struct{ status }

func postMessage(c call, post func(string) (*messageStatus, error)) error {
	resp, err := post(strings.ToLower(strings.TrimSpace(c.name)))
	if err != nil {
		return err
	}
	if resp == nil {
		return errors.New("nil response")
	}
	if resp.ret != 0 || resp.code != 0 {
		fmt.Println("expired", resp.ret, resp.code, resp.text, len(c.args))
		return fmt.Errorf("failed: ret=%d code=%d text=%s", resp.ret, resp.code, resp.text)
	}
	return nil
}

func postTyping(c call, post func(string) (*typingStatus, error)) error {
	resp, err := post(strings.ToLower(strings.TrimSpace(c.name)))
	if err != nil { // want `; take a pointer to resp.status, of a type both copies hold, as no type parameter can use its fields; test resp for nil in each caller and pass the answer, reading its fields only where it is not nil$`
		return err
	}
	if resp == nil {
		return errors.New("nil response")
	}
	if resp.ret != 0 || resp.code != 0 {
		fmt.Println("expired", resp.ret, resp.code, resp.text, len(c.args))
		return fmt.Errorf("failed: ret=%d code=%d text=%s", resp.ret, resp.code, resp.text)
	}
	return nil
}

// showProgress has the struct and countProgress a pointer to it: one
// parameter of one type takes both. From gastown's molecule_status.go.
type progress struct {
	done, total int
	next        []string
}

func showProgress(c call, say func(string)) int {
	var p progress
	for i, a := range c.args {
		p.total++
		if strings.HasPrefix(a, "done:") {
			p.done++
		} else {
			p.next = append(p.next, fmt.Sprint(i, ":", strings.TrimSpace(a)))
		}
	}
	say(fmt.Sprintf("%s: %d of %d done, %d left", c.name, p.done, p.total, len(p.next)))
	return p.total
}

func countProgress(c call, p *progress, say func(string)) bool {
	if p == nil {
		return false
	}
	for i, a := range c.args { // want `: move the shared statements into one function both call(; pass a pointer to p, which these lines change in place)?$`
		p.total++
		if strings.HasPrefix(a, "done:") {
			p.done++
		} else {
			p.next = append(p.next, fmt.Sprint(i, ":", strings.TrimSpace(a)))
		}
	}
	say(fmt.Sprintf("%s: %d of %d done, %d left", c.name, p.done, p.total, len(p.next)))
	return true
}

// fastIterator embeds slowIterator, whose fields both set: the function is
// slowIterator's. From prometheus' float_histogram_st.go.
type slowIterator struct {
	sum, count int
	words      []string
}

type fastIterator struct {
	slowIterator
	start int
}

func (it *slowIterator) next(c call) bool {
	if len(c.args) == 0 {
		return false
	}
	for i, a := range c.args {
		it.sum += len(a) * (i + 1)
		it.count++
		it.words = append(it.words, strings.TrimSpace(a))
	}
	if it.sum > 100 && len(it.words) > it.count {
		it.sum = 100
	}
	return it.count > 0
}

func (it *fastIterator) next(c call) bool {
	it.start++
	for i, a := range c.args { // want `; take a pointer to it.slowIterator, of a type both copies hold, as no type parameter can use its fields$`
		it.sum += len(a) * (i + 1)
		it.count++
		it.words = append(it.words, strings.TrimSpace(a))
	}
	if it.sum > 100 && len(it.words) > it.count {
		it.sum = 100
	}
	return it.count > 0
}
