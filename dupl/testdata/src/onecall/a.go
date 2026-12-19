package fixture

import (
	"fmt"
	"sync"
)

type config struct{ models []string }

type handler struct {
	mu   sync.Mutex
	path string
}

func load(string) (*config, error)           { return &config{}, nil }
func normalizeProviders(*config)             {}
func normalizeNames(*config)                 {}
func fail(w *[]string, msg string, code int) { *w = append(*w, fmt.Sprint(code, msg)) }

// update and remove share a preamble but for the normalizing call: one of
// them is likely the wrong one, and the finding says so.
func (h *handler) update(w *[]string, idx int, name string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	cfg, err := load(h.path)
	if err != nil {
		fail(w, fmt.Sprintf("Failed to load config: %v", err), 500)
		return
	}
	normalizeProviders(cfg)
	if idx < 0 || idx >= len(cfg.models) {
		fail(w, fmt.Sprintf("Index %d out of range (0-%d)", idx, len(cfg.models)-1), 404)
		return
	}
	cfg.models[idx] = name
}

func (h *handler) remove(w *[]string, idx int) {
	h.mu.Lock() // want `lines 39-50 duplicate lines 23-34 of a.go \(handler.update\), but for one call, normalizeNames here and normalizeProviders there: a near-copy that differs in one call is where a mismatch hides, so check each copy calls the one it needs, then move lines 41-50 into one function both call, and leave .defer h.mu.Unlock\(\). \(line 40\) in each copy: in a shared function it would run when that function returns, before the statements that need it; the returns at lines 44 and 49 must still end each caller, so also return a bool each caller checks; return cfg, which later statements of the caller read; if both are right, pass that call in as a func, generic over its result where the two return different types$`
	defer h.mu.Unlock()
	cfg, err := load(h.path)
	if err != nil {
		fail(w, fmt.Sprintf("Failed to load config: %v", err), 500)
		return
	}
	normalizeNames(cfg)
	if idx < 0 || idx >= len(cfg.models) {
		fail(w, fmt.Sprintf("Index %d out of range (0-%d)", idx, len(cfg.models)-1), 404)
		return
	}
	cfg.models = append(cfg.models[:idx], cfg.models[idx+1:]...)
}
