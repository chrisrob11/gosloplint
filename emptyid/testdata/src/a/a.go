package a

import (
	"errors"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"
)

// nil-error: the guard returns a nil error, so an empty ID reports success.

func saveReturnNil(accountID string) error {
	if accountID == "" { // want `guard on empty accountID exits silently with a nil error, so a call that lost its ID reports success: read saveReturnNil's callers; if each must have one, return an error such as fmt.Errorf\("saveReturnNil: empty accountID"\); if one may pass none \(an optional flag, a field not set yet\), an error would break it, so keep the guard and say in saveReturnNil's doc comment that an empty accountID is a no-op`
		return nil
	}
	return nil
}

// A lease check skipped on an empty lease ID lets the caller through: the
// security check the function exists for never runs.
func enforceTabLease(tabID, owner string) error {
	if tabID == "" { // want `guard on empty tabID exits silently with a nil error`
		return nil
	}
	if owner != "me" {
		return errors.New("tab is leased to someone else")
	}
	return nil
}

type S struct{ UserID string }

func saveSelector(s S) error {
	if s.UserID == "" { // want `guard on empty s.UserID`
		return nil
	}
	return nil
}

func saveReversed(orderID string) error {
	if "" == orderID { // want `guard on empty orderID`
		return nil
	}
	return nil
}

// nil, nil from a function asked to create something is the same success.
func createMultiNil(orderID string) (*int, error) {
	if orderID == "" { // want `guard on empty orderID`
		return nil, nil
	}
	return nil, nil
}

// A no-op before the exit does not make the guard loud.
func saveCountsThenReturns(orderID string, n *int) error {
	if orderID == "" { // want `guard on empty orderID`
		*n++
		return nil
	}
	return nil
}

// A named empty constant is the same test.
const none = ""

func saveNamedConstant(userID string) error {
	if userID == none { // want `guard on empty userID`
		return nil
	}
	return nil
}

// The default suffixes include name.
func saveByName(name string) error {
	if name == "" { // want `guard on empty name`
		return nil
	}
	return nil
}

// Snake case splits the same way.
func saveSnake(order_id string) error {
	if order_id == "" { // want `guard on empty order_id`
		return nil
	}
	return nil
}

// Compound guards: the emptiness test rides along with another.

func saveOrBeforeOK(userID string, ok bool) error {
	if userID == "" || !ok { // want `guard on empty userID`
		return nil
	}
	return nil
}

func saveAndJoined(accountID string, ok bool) error {
	if ok && accountID == "" { // want `guard on empty accountID`
		return nil
	}
	return nil
}

func saveNestedOr(a, b bool, orderID string) error {
	if a || b || orderID == "" { // want `guard on empty orderID`
		return nil
	}
	return nil
}

func saveParenthesised(ok bool, userID string) error {
	if !ok || (userID == "") { // want `guard on empty userID`
		return nil
	}
	return nil
}

// One guard is one finding, even when both operands are identifiers.
func saveTwoIdents(userID, orderID string) error {
	if userID == "" || orderID == "" { // want `guard on empty userID`
		return nil
	}
	return nil
}

// len(x) == 0 on a string or a []byte is the same test as x == "".

func saveLenString(leaseID string) error {
	if len(leaseID) == 0 { // want `guard on empty leaseID`
		return nil
	}
	return nil
}

func saveZeroLenBytes(leaseID []byte) error {
	if 0 == len(leaseID) { // want `guard on empty leaseID`
		return nil
	}
	return nil
}

func saveLenSelector(c struct{ lastKey []byte }) error {
	if len(c.lastKey) == 0 { // want `guard on empty c.lastKey`
		return nil
	}
	return nil
}

type Request struct{ ID func() string }

func saveLenCall(req Request) error {
	if len(req.ID()) == 0 { // want `guard on empty req.ID`
		return nil
	}
	return nil
}

// The switch spelling.

func saveSwitchReturn(userID string) error {
	switch userID {
	case "": // want `guard on empty userID`
		return nil
	}
	return nil
}

// A map entry is named by its key; any other index by its container.

func saveMapKey(m map[string]string) error {
	if m["userID"] == "" { // want `guard on empty userID`
		return nil
	}
	return nil
}

func saveSliceIndex(ids []string) error {
	if ids[0] == "" { // want `guard on empty ids`
		return nil
	}
	return nil
}

// Plurals are reachable.

func savePlurals(userIDs, IDs, ids, accountIds string) error {
	if userIDs == "" { // want `guard on empty userIDs`
		return nil
	}
	if IDs == "" { // want `guard on empty IDs`
		return nil
	}
	if ids == "" { // want `guard on empty ids`
		return nil
	}
	if accountIds == "" { // want `guard on empty accountIds`
		return nil
	}
	return nil
}

// A function that removes and has an error result can say the ID was empty
// at no cost, so it is still reported.
func deleteSessions(userID string) error {
	if userID == "" { // want `guard on empty userID`
		return nil
	}
	return nil
}

// fail-open: a permission check that grants an empty ID.

type AttemptLimiter struct{ attempts map[string]int }

// A login rate limiter that lets an empty key through is not rate limited.
func (l *AttemptLimiter) Allow(key string) (bool, time.Duration) {
	if l == nil {
		return true, 0
	}
	key = strings.TrimSpace(key)
	if key == "" { // want `guard on empty key exits silently by granting permission, so Allow lets every call with no key through unchecked: check the empty key like any other, so all calls with none share one bucket, or reject it where it is read so it never reaches Allow`
		return true, 0
	}
	return l.attempts[key] < 5, 0
}

func canEdit(userID string) bool {
	if userID == "" { // want `guard on empty userID exits silently by granting permission, so canEdit lets every call`
		return true
	}
	return false
}

func isActionAllowed(tokenID string) (bool, error) {
	if tokenID == "" { // want `guard on empty tokenID`
		return true, nil
	}
	return false, nil
}

// A bool result named allowed is the permission.
func GrantRole(roleID string) (allowed bool) {
	if roleID == "" { // want `guard on empty roleID`
		return true
	}
	return false
}

// Not reported: true from a bool that is not a grant. Each was read as
// "fail open" and "deny" would have broken it.

// The bool says skip: an empty tar entry is skipped, not allowed.
func validateTarName(name string) (cleaned string, skip bool, err error) {
	if name == "" {
		return "", true, nil
	}
	return name, false, nil
}

// A filter predicate: a frame with no event name is a separator, passed on.
func responsesEnumAllowed(eventName string) bool {
	if eventName == "" {
		return true
	}
	return false
}

// A conservative "may be" predicate: true is the safe answer.
func mayBeIn(name string, dirs []string) bool {
	if name == "" {
		return true
	}
	return len(dirs) > 0
}

// ok says the choice is a literal address, not a reference to look up.
func ResolveProxy(choiceID string) (addr string, ok bool) {
	if choiceID == "" {
		return choiceID, true
	}
	return "", false
}

// A grant verb with a bool named ok is a lookup, not a permission.
func canReach(hostName string) (host string, ok bool) {
	if hostName == "" {
		return "", true
	}
	return hostName, true
}

// Two bools: neither is plainly the permission.
func allowPair(key string) (bool, bool) {
	if key == "" {
		return true, true
	}
	return false, false
}

// A value the function read itself: an omitted name in a grant record
// grants every resource of the kind, as the spec says.
func secretGranted(grants []map[string]string, secretName string) bool {
	for _, to := range grants {
		name := to["name"]
		if name == "" || name == secretName {
			return true
		}
	}
	return false
}

// no-op: a function with no results whose name promises an effect returns
// early, so a caller that lost the ID never learns its call did nothing.

func saveSession(sessionKey string) {
	if sessionKey == "" { // want `guard on empty sessionKey exits silently: saveSession returns early and tells no one, so a caller that lost the ID never learns the call did nothing: log it, return an error, or validate the ID at the caller and drop the guard; if a caller may pass none, say in the doc comment that an empty sessionKey is a no-op`
		return
	}
	_ = sessionKey
}

// Not reported: bare's name promises nothing; returning is its answer for
// an empty key.
func bare(sessionKey string) {
	if sessionKey == "" {
		return
	}
	_ = sessionKey
}

type Bindings struct{ m map[string]string }

func (b *Bindings) BindSession(sessionID, instanceID string) {
	if b == nil || sessionID == "" || instanceID == "" { // the nil test makes it a guard on inputs, not a lost ID
		return
	}
	b.m[sessionID] = instanceID
}

func (l *AttemptLimiter) RecordFailure(key string) {
	if key == "" { // want `guard on empty key exits silently: RecordFailure counts nothing for a call with no key, so such calls are never limited: have it and the limiter's check, the method that allows or denies, both use one shared key for an empty key, as counting here alone limits nothing if the check lets the empty one through; or reject it where it is read$`
		return
	}
	l.attempts[key]++
}

func switchBare(s S) {
	switch s.UserID {
	case "": // want `guard on empty s.UserID`
		return
	}
	_ = s
}

// Not reported: continue filters an empty entry out of data, which is what
// a loop over input is for.

func continues(ids []string) {
	for _, id := range ids {
		if id == "" {
			continue
		}
		_ = id
	}
}

func orAfterOK(tup []any) {
	for _, v := range tup {
		orderID, ok := v.(string)
		if !ok || orderID == "" {
			continue
		}
		_ = orderID
	}
}

func switchContinue(ids []string) {
	for _, recordID := range ids {
		switch recordID {
		case "":
			continue
		}
		_ = recordID
	}
}

// Not reported: nil from a lookup with no error result means "absent".

type Session struct{}

func findSession(sessionID string) *Session {
	if sessionID == "" {
		return nil
	}
	return &Session{}
}

func labelsFor(name string) (map[string]string, []string) {
	if name == "" {
		return nil, nil
	}
	return map[string]string{}, []string{}
}

// Not reported: an empty slice or map of IDs is nothing to do.

func lenSlice(ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	return nil
}

func lenInOr(ok bool, userIDs []string) error {
	if !ok || len(userIDs) == 0 {
		return nil
	}
	return nil
}

func lenMap(keys map[string]bool) {
	if len(keys) == 0 {
		return
	}
	_ = keys
}

// Not reported: removing what was never stored is rightly nothing to do, as
// delete on a missing map key is, and a function with no results has no
// cheap way to say more.

func (b *Bindings) ClearSession(sessionID string) {
	if b == nil || sessionID == "" {
		return
	}
	delete(b.m, sessionID)
}

func (l *AttemptLimiter) Reset(key string) {
	if key == "" {
		return
	}
	delete(l.attempts, key)
}

// Not reported: in a function literal the early return skips one item, as
// continue does: an event listener, a visitor, a walk func.

func subscribe(on func(func(actorID string))) {
	on(func(actorID string) {
		if actorID == "" {
			return
		}
		_ = actorID
	})
}

func walk(ids []string, visit func(string) error) error {
	return walkAll(ids, func(nodeID string) error {
		if nodeID == "" {
			return nil
		}
		return visit(nodeID)
	})
}

func walkAll(ids []string, f func(string) error) error {
	for _, id := range ids {
		if err := f(id); err != nil {
			return err
		}
	}
	return nil
}

// Not reported: a value the function computed or loaded itself is what it
// found, not what a caller dropped; empty is often a legitimate state of it.

type config struct{ Token, WorkspaceID, ProjectID string }

func loadConfig() config { return config{} }

func alreadyConfigured(url string) error {
	cfg := loadConfig()
	if url == "x" && cfg.Token == "" && cfg.WorkspaceID == "" {
		return nil
	}
	return nil
}

func NewClientFromEnv() (*Session, error) {
	appID := os.Getenv("APP_ID")
	if appID == "" {
		return nil, nil
	}
	return &Session{}, nil
}

func checkProjectID() error {
	expectedID := loadConfig().ProjectID
	if expectedID == "" {
		return nil
	}
	return nil
}

func (s service) focusOf() string { return "" }

func (s service) toggleFocus() {
	id := s.focusOf()
	if id == "" {
		return
	}
	_ = id
}

func lenLocal() error {
	if len(loadConfig().ProjectID) == 0 {
		return nil
	}
	return nil
}

// Not reported: removing on a condition is idempotent by its name, so
// nothing to remove is success, as os.RemoveAll on a missing path is.
func clearActiveIfMatches(machineKey, id string) error {
	if machineKey == "" || id == "" {
		return nil
	}
	return nil
}

// Not reported: the doc says an empty ID is a no-op, so callers rely on it.

// BindInstance associates a session with an instance. Pass an empty
// instance id to no-op; pass an empty session id to no-op.
func (b *Bindings) BindInstance(sessionID, instanceID string) {
	if b == nil || sessionID == "" || instanceID == "" {
		return
	}
	b.m[sessionID] = instanceID
}

// Not reported: a name starting try or maybe says the call is best effort.

func (s service) trySetThreadName(threadID, name string) {
	if name == "" {
		return
	}
	_ = threadID
}

func maybeRecordRunID(runID string) error {
	if runID == "" {
		return nil
	}
	return nil
}

// Not reported: the guard is an idempotent "nothing left to do": an empty
// key would only pollute the map.
func (b *Bindings) markSeen(windowID string) {
	if windowID == "" || b.m[windowID] != "" {
		return
	}
	b.m[windowID] = "seen"
}

// Not reported: a bare return from a function with named results returns
// whatever they hold.
func named(userID string) (n int, err error) {
	if userID == "" {
		return
	}
	return 1, nil
}

// Not reported: a permission check that denies an empty ID fails closed.
func allowDenies(key string) bool {
	if key == "" {
		return false
	}
	return true
}

// Not reported: true from a function that grants nothing.
func hasDefault(configName string) bool {
	if configName == "" {
		return true
	}
	return false
}

// Not reported: the guard is loud.

func returnsError(userID string) error {
	if userID == "" {
		return errors.New("empty userID")
	}
	return nil
}

func panics(userID string) {
	if userID == "" {
		panic("empty userID")
	}
}

func wraps(userID string) error {
	if userID == "" {
		return fmt.Errorf("empty %s", userID)
	}
	return nil
}

func warnsFirst(userID string) error {
	if userID == "" {
		userID = "default"
		slog.Warn("defaulted", "user_id", userID)
		return nil
	}
	return nil
}

func logsAtDebug(eventID string) {
	if eventID == "" {
		slog.Debug("relay: event without an id")
		return
	}
}

type logger struct{}

func (logger) Info(string) {}

type service struct{ logger logger }

func (s service) logsThroughAField(taskID string) {
	if taskID == "" {
		s.logger.Info("no task")
		return
	}
}

func printsFirst(profileID string) {
	if profileID == "" {
		fmt.Fprintf(os.Stderr, "no profile\n")
		return
	}
}

func stdLog(jobID string) {
	if jobID == "" {
		log.Printf("no job")
		return
	}
}

func handler(w http.ResponseWriter, r *http.Request) {
	tabID := r.URL.Query().Get("tab")
	if tabID == "" {
		writeJSON(w, http.StatusBadRequest, "tab required")
		return
	}
}

func writeJSON(http.ResponseWriter, int, any) {}

func sendsFirst(results chan<- string, sessionID string) {
	if sessionID == "" {
		results <- "failed: no session"
		return
	}
}

type run struct{ finalError string }

func setsAnError(r *run, sessionID string) {
	if sessionID == "" {
		r.finalError = "no session ID"
		return
	}
}

func setsAnErrorVar(sessionID string) (err error) {
	if sessionID == "" {
		err = errors.New("no session")
		return
	}
	return nil
}

func compoundLoud(ok bool, userID string) error {
	if !ok || userID == "" {
		return errors.New("x")
	}
	return nil
}

func lenLoud(leaseID []byte) error {
	if len(leaseID) == 0 {
		return errors.New("x")
	}
	return nil
}

func switchLoud(userID string) error {
	switch userID {
	case "":
		return errors.New("x")
	}
	return nil
}

func switchWarnsFirst(userID string) error {
	switch userID {
	case "":
		userID = "default"
		slog.Warn("defaulted", "user_id", userID)
		return nil
	}
	return nil
}

// Not reported: the subject is a value, not an identifier. Checking a value
// for emptiness is ordinary input validation.

func plainValue(comment string) error {
	if comment == "" {
		return nil
	}
	return nil
}

func compoundPlainValue(comment string, ok bool) error {
	if !ok || comment == "" {
		return nil
	}
	return nil
}

func switchPlainValue(comment string) error {
	switch comment {
	case "":
		return nil
	}
	return nil
}

func mapKeyValue(m map[string]string) error {
	if m["comment"] == "" {
		return nil
	}
	return nil
}

func sliceIndexValue(rows []string) error {
	if rows[0] == "" {
		return nil
	}
	return nil
}

// Matching whole words keeps these out: each ends in id or ids as letters.
func notWords(valid, invalid, grid, rapid, solid, grids, solids, rapids string) error {
	if valid == "" || invalid == "" || grid == "" || rapid == "" || solid == "" {
		return nil
	}
	if grids == "" || solids == "" || rapids == "" {
		return nil
	}
	return nil
}

// Not reported: a fork, not a skip.

func hasElse(userID string) error {
	if userID == "" {
		return nil
	} else {
		return nil
	}
}

func compoundElse(ok bool, userID string) error {
	if !ok || userID == "" {
		return nil
	} else {
		return nil
	}
}

// Not reported: not an emptiness test.

func notEmptyTest(userID string) error {
	if userID == "x" {
		return nil
	}
	return nil
}

func lenOne(ids string) error {
	if len(ids) == 1 {
		return nil
	}
	return nil
}

func lenPositive(ids string) error {
	if len(ids) > 0 {
		return nil
	}
	return nil
}

func capZero(ids []byte) error {
	if cap(ids) == 0 {
		return nil
	}
	return nil
}

// A local named len is not the builtin.
func shadowedLen(ids string) error {
	len := func(string) int { return 1 }
	if len(ids) == 0 {
		return nil
	}
	return nil
}

func otherCase(userID string) error {
	switch userID {
	case "x":
		return nil
	}
	return nil
}

func tagless(userID string) error {
	switch {
	case userID == "":
		return nil
	}
	return nil
}

func twoValues(userID string) error {
	switch userID {
	case "", "x":
		return nil
	}
	return nil
}

// Not reported: the body returns a value.
func returnsValue(userID string) (int, error) {
	if userID == "" {
		return 0, nil
	}
	return 1, nil
}

// Not reported: the default suffixes do not include ref.
func notConfigured(tableRef string) error {
	if tableRef == "" {
		return nil
	}
	return nil
}

// fail-open outside a rate limiter: deny the empty ID; a flag beside it
// does not hide a grant.

type router struct{ cfg struct{ Strict bool } }

func (o *router) allowCrossInstance(ownerID string) bool {
	if !o.cfg.Strict || ownerID == "" { // want `guard on empty ownerID exits silently by granting permission, so allowCrossInstance lets every call with no ownerID through unchecked: deny it \(return false\), or reject it where it is read so it never reaches allowCrossInstance`
		return true
	}
	return false
}

// Not reported: empty is one of the defaults the guard names.

func ensureNetwork(name string) error {
	if name == "" || name == "host" {
		return nil
	}
	return errors.New("create " + name)
}

const presetDefault = "default"

func applyPreset(name string) error {
	if name == "" || name == presetDefault {
		return nil
	}
	return errors.New("load " + name)
}

// Not reported: a feature flag already makes the call a no-op.

type promote struct{ Scope bool }

type scope struct{ name string }

func setScopeContext(sc scope, s promote) error {
	if !s.Scope || sc.name == "" {
		return nil
	}
	return errors.New("cache " + sc.name)
}

// Not reported: a comment says what the empty value means.

// ValidateKey returns an error if the key is not valid.
func ValidateKey(key string) error {
	if key == "" {
		// Root node.
		return nil
	}
	return errors.New("bad key " + key)
}

func checkIdentity(expectedProjectID string) error {
	// An empty id means "no assertion available", not "mismatch".
	if expectedProjectID == "" {
		return nil
	}
	return errors.New("project " + expectedProjectID)
}

// Not reported: a removal that takes a missing target as done is
// idempotent, so nothing to remove is success.

const codeNotFound = 404

func removeContainer(idOrName string) error {
	if idOrName == "" {
		return nil
	}
	if status := len(idOrName); status == codeNotFound || status < 300 {
		return nil
	}
	return errors.New("remove " + idOrName)
}

// Not reported: the call has nothing to do only when every input is
// empty.

func writeGatewayEnv(vars map[string]string, names []string, agentID string) {
	if len(vars) == 0 && len(names) == 0 && agentID == "" {
		return
	}
	fmt.Println(vars, names, agentID)
}

// Not reported: a fire-and-forget queue drops when full, by design.

type tracker struct{ queue chan string }

func (t *tracker) queueReconstruction(namespace, name string) {
	if namespace == "" || name == "" {
		return
	}
	select {
	case t.queue <- namespace + "/" + name:
	default:
	}
}

// Not reported: one of several "if missing, stop adding" steps of a
// result already begun.

type larkConfig struct{ AppID string }

func enrichGrantError(result map[string]any, cfg *larkConfig, code int) {
	result["code"] = code
	if cfg == nil || cfg.AppID == "" {
		return
	}
	result["console_url"] = "https://console/" + cfg.AppID
}

// Not reported: a parsed name recorded as a map key is data to filter.

func addParamName(dst map[string]bool, name string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	dst[name] = true
}

// Reported: an ID stored as a map key is still a dropped ID.

func (b *Bindings) storeSession(sessionID string) {
	if sessionID == "" { // want `guard on empty sessionID exits silently: storeSession returns early`
		return
	}
	b.m[sessionID] = "x"
}
