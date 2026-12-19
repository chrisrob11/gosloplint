package a

// Reported: Send's name promises a delivery, and an empty recipient makes
// it silently send nothing.
func (b *Bindings) SendMessage(recipientID, text string) {
	if recipientID == "" { // want `guard on empty recipientID exits silently: SendMessage returns early`
		return
	}
	b.m[recipientID] = text
}

// Not reported, from the v0.13.0 audit: functions whose names promise no
// effect, or whose doc says best effort, have nothing to do for an empty
// ID.

// rememberPointerPosition caches a tab's pointer; an empty tab has none.
func (b *Bindings) rememberPointerPosition(tabID string, x float64) {
	if tabID == "" {
		return
	}
	b.m[tabID] = "x"
}

// forEachIDRef calls fn at each mention of id in text: an empty id has none.
func forEachIDRef(text, id string, fn func(start, end int)) {
	if id == "" {
		return
	}
	fn(0, len(text))
}

// publishSessionInterrupt asks the server to interrupt the session. Best
// effort: a session never observed keeps the old behaviour.
func publishSessionInterrupt(sessionID string, post func(string)) {
	if sessionID == "" {
		return
	}
	post("/api/session/" + sessionID + "/interrupt")
}

type turn struct{ chatID string }

type loop struct{ bus func(string) }

// publishInterim has nothing to publish to without a turn, a chat or a bus.
func (l *loop) publishInterim(t *turn, content string) {
	if t == nil || t.chatID == "" || l == nil || l.bus == nil {
		return
	}
	l.bus(t.chatID + content)
}

// publishReasoning has nothing to publish without a text, whoever it is for.
func (l *loop) publishReasoning(text, chatID string) {
	if text == "" || chatID == "" {
		return
	}
	l.bus(chatID + text)
}

// A scope's type and its ID are one address: the message is still lost.
func (b *Bindings) broadcastToScope(scopeType, scopeID, text string) {
	if scopeType == "" || scopeID == "" { // want `guard on empty scopeID exits silently: broadcastToScope returns early`
		return
	}
	b.m[scopeType+scopeID] = text
}

// recordRun counts a run with no ID as excluded, so the guard is not silent.
func (b *Bindings) recordRun(runID string) {
	if runID == "" {
		b.exclude("run unavailable")
		return
	}
	b.m[runID] = "x"
}

func (b *Bindings) exclude(reason string) { b.m[reason] = "excluded" }

// persistStream's stream has no ID once its recording failed, a state
// failed knows.
type stream struct{ id string }

func (b *Bindings) persistStream(st *stream) {
	if st.id == "" {
		return
	}
	b.m[st.id] = "x"
}

func failed(st *stream) bool { return st.id == "" }
