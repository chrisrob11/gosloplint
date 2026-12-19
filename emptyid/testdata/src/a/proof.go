package a

import (
	"errors"
	"fmt"
	"os"
)

// Not reported: the function was asked a question, or takes a step only
// when its input is there, and nil is its answer for an empty value.

// connect's empty name is the default use: attach to the last session.
func ensureAttachTarget(sessionName string, create bool) error {
	if sessionName == "" || create {
		return nil
	}
	return errors.New("no session " + sessionName)
}

// A credential chain: nil, nil says this provider has none.
func resolveToken(appID string) (*string, error) {
	if appID == "" || appID != os.Getenv("APP_ID") {
		return nil, nil
	}
	return &appID, nil
}

// settingsOff removes what a provider wrote; no provider is active when its
// ID is empty.
func settingsOff(path, providerID string) error {
	if providerID == "" {
		return nil
	}
	return os.Remove(path + providerID)
}

// addParentEdge adds the --parent edge, if requested.
func addParentEdge(issueID, parentID string) error {
	if parentID == "" {
		return nil
	}
	return errors.New(issueID + parentID)
}

// clearReminders is best-effort cleanup after a reply.
func clearReminders(threadID string) error {
	if threadID == "" {
		return nil
	}
	return os.Remove(threadID)
}

// The empty name is a theme of its own: the case does its work, then says it
// went well.
func setTheme(themeName string) error {
	switch themeName {
	case "":
		useDefaultTheme()
		return nil
	}
	return errors.New(themeName)
}

func useDefaultTheme() {}

// Reported even where the function only reads: another method of the type
// refuses an empty ID. That does not make one a mistake here (from tuios,
// attach takes a default session where resurrect needs a name), so the
// callers decide.

type routes struct{ byChat map[string]string }

func (r *routes) Resolve(chatID string) (*string, error) {
	if chatID == "" { // want `guard on empty chatID exits silently with a nil error, so a call that lost its ID reports success, though Bind returns an error for one: read Resolve's callers; if each must have one, return an error such as fmt.Errorf\("Resolve: empty chatID"\); if one may pass none .*, an error would break it, so keep the guard`
		return nil, nil
	}
	v := r.byChat[chatID]
	return &v, nil
}

func (r *routes) Bind(chatID, to string) error {
	if to == "" || len(chatID) == 0 {
		return fmt.Errorf("bind: empty chatID or route")
	}
	r.byChat[chatID] = to
	return nil
}

// The other type's methods say nothing about this one's.
type names struct{}

func (names) Resolve(chatID string) (*string, error) {
	if chatID == "" {
		return nil, nil
	}
	return &chatID, nil
}

// Between functions, only a name of two words or more is the same value.

func openLedger(ledgerID, id string) error {
	if ledgerID == "" || id == "" {
		return errors.New("openLedger: empty ID")
	}
	return nil
}

func readLedger(ledgerID string) (*int, error) {
	if ledgerID == "" { // want `, though openLedger returns an error for one: read readLedger's callers; `
		return nil, nil
	}
	return new(int), nil
}

func readEntry(id string) (*int, error) {
	if id == "" {
		return nil, nil
	}
	return new(int), nil
}

// The doc says so itself.

// readShard reads a shard. An empty shardID is an error.
func readShard(shardID string) (*int, error) {
	if shardID == "" { // want `, but readShard's doc comment says an empty one is not allowed: `
		return nil, nil
	}
	return new(int), nil
}

// Every caller tests the value first, so the guard can go.

func loadTask(taskID string) (*int, error) {
	if taskID == "" { // want `reports success: every caller tests it first, so drop the guard, or return an error such as fmt.Errorf\("loadTask: empty taskID"\) for the next caller that does not$`
		return nil, nil
	}
	return new(int), nil
}

func startTask(taskID string, others []string) error {
	if len(taskID) == 0 {
		return errors.New("no task")
	}
	for _, other := range others {
		if other == "" {
			continue
		}
		if _, err := loadTask(other); err != nil {
			return err
		}
	}
	if next := os.Getenv("NEXT"); next != "" && taskID != next {
		if _, err := loadTask(next); err != nil {
			return err
		}
	}
	if _, err := loadTask("root"); err != nil {
		return err
	}
	_, err := loadTask(taskID)
	return err
}

// One caller that does not is enough to leave it alone.

func loadJob(jobID string) (*int, error) {
	if jobID == "" {
		return nil, nil
	}
	return new(int), nil
}

func startJob(jobID string) error {
	if jobID != "" {
		if _, err := loadJob(jobID); err != nil {
			return err
		}
	}
	_, err := loadJob(os.Getenv("JOB"))
	return err
}

// getDetails reads an issue's details. A 404 is (nil, nil) rather than an
// error here, so each read maps its own empty answer onto it. From beads'
// getIssueDetails: the doc refuses no empty ID.
func getDetails(issueRef, issueKey, detailID string) (*int, error) {
	if detailID == "" {
		return nil, nil
	}
	return new(int), nil
}
