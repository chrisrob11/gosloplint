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
