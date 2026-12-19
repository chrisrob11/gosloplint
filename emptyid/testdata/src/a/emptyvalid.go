package a

import (
	"errors"
	"strings"
)

// Not reported: empty is a valid value the code documents or handles, so
// "return an error" would break every caller that leaves it out.

// The doc says an empty name is allowed.
//
// An empty name is allowed: the manager generates one.
func ValidateSessionName(name string) error {
	if name == "" {
		return nil
	}
	if strings.TrimSpace(name) != name {
		return errors.New("session name has spaces")
	}
	return nil
}

// overrideName validates an environment name. An empty name means that no
// override was requested.
func overrideName(name string) error {
	if name == "" {
		return nil
	}
	return errors.New("bad " + name)
}

// pushKey says what is wrong with a push key ("" is off), or nil.
func pushKey(key string) error {
	if key == "" || strings.HasPrefix(key, "SCT") {
		return nil
	}
	return errors.New("bad key")
}

// A validator of an optional value: its nil says nothing is wrong, and an
// empty folder is one it has nothing to check in.
func validateCustomFolder(mailboxID, folderID string) error {
	if folderID == "" {
		return nil
	}
	return errors.New(mailboxID + folderID)
}

// The empty key is one more case the check does not apply to, beside a
// kind test.

type applyItem struct {
	Kind   int
	Create *struct{ Key string }
}

const itemCreate = 1

func bindKey(item applyItem, keys map[string]string) error {
	if item.Kind != itemCreate || item.Create == nil || item.Create.Key == "" {
		return nil
	}
	if _, ok := keys[item.Create.Key]; !ok {
		return errors.New("unbound key")
	}
	return nil
}

// Another function tests the same field for emptiness: no worker started
// yet is a state the code knows.

type taskContainers struct{ workerID string }

func ensureWorkerStarted(tc *taskContainers) error {
	if tc.workerID == "" {
		return nil
	}
	return errors.New("restart " + tc.workerID)
}

func captureWorker(tc *taskContainers) bool {
	return tc.workerID != ""
}

// A comment right above names the field and says when it is set.

type podSpec struct{ NodeName string }
type pod struct{ Spec podSpec }

func registerPod(p *pod) error {
	// node_name is required and immutable, so the pod is registered once it
	// is scheduled.
	if p.Spec.NodeName == "" {
		return nil
	}
	return errors.New("register " + p.Spec.NodeName)
}

// The lookup after the guard passes a missing entry the same way, so the
// guard is a shortcut.

type tabLock struct{ Owner string }

var locks = map[string]*tabLock{}

func lockInfo(tabID string) *tabLock { return locks[tabID] }

func enforceLease(tabID, owner string) error {
	if tabID == "" {
		return nil
	}
	lock := lockInfo(tabID)
	if lock == nil {
		return nil
	}
	if lock.Owner != owner {
		return errors.New("locked")
	}
	return nil
}

// Reported: a doc that says empty is not allowed does not excuse it.

// storeName stores a name. An empty name is not allowed.
func storeName(name string) error {
	if name == "" { // want `guard on empty name exits silently with a nil error`
		return nil
	}
	return errors.New(name)
}
