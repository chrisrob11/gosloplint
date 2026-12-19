// Package bodyfix holds long comments in function bodies whose fix is not
// to extract code: each names the fix that fits where it sits.
package bodyfix

import (
	"errors"
	"io"
	"strings"
)

type job struct {
	scripts []string
	perms   map[string]bool
}

func scan(string) []string                    { return nil }
func infer([]string) (map[string]bool, error) { return nil, nil }

// From gh-aw: a comment opening an undocumented function explains all of
// it, so it is the function's doc. Following "extract" moves every line.
func cachePermissions(j *job) error {
	// Cache scripts from setup and pre-steps and the inferred permissions // want `body-doc: comment in a function body is 5 lines, limit 3: it opens cachePermissions and explains the whole function: move what a caller needs into cachePermissions's doc comment, and cut what narrates the lines below, or exempt`
	// once, to avoid redundant extraction and inference later. The
	// activation steps are injected into the built-in activation job, so
	// scan their scripts and keep permission inference aligned with the
	// emitted steps.
	j.scripts = scan("setup")
	j.scripts = append(j.scripts, scan("pre")...)
	perms, err := infer(j.scripts)
	if err != nil {
		return err
	}
	j.perms = perms
	return nil
}

// Copy reads one entry. From pentagi: the comment is mostly the story of a
// bug the change fixed, which belongs in the commit.
func Copy(dst *strings.Builder, r io.Reader, size int64) error {
	if size < 0 {
		return errors.New("negative size")
	}
	// Copied rather than read into a full-size buffer. Read returns // want `body-history: comment in a function body is 5 lines, limit 3: it recounts history \("the previous code"\): cut the story of the change, which belongs in the commit message, and keep the reason the code is written as it is, or exempt`
	// whatever the body has to hand, typically far less than the entry,
	// and the previous code discarded that count and appended the whole
	// buffer, so everything past the first chunk arrived as NUL bytes,
	// and the editor wrote that padding back to the file.
	if _, err := io.CopyN(dst, r, size); err != nil && err != io.EOF {
		return err
	}
	return nil
}

// Formats is a table. From larkcli: a comment between the rows of a
// literal has no statements below it to extract.
func Formats() []string {
	return []string{
		"yyyy-mm-dd", "yyyy-mm",
		// Year-less presets carry no 'yy' and were inferred as numbers, so // want `body-why: comment in a function body is 4 lines, limit 3: it sits inside a composite literal, where there are no statements to extract: trim it to the why of the lines it sits on, and move the rest to the doc comment of the declaration that holds it, or exempt`
		// the column read back raw serials; they are dates, and m/d must
		// read as one like yyyy-mm-dd does, with the same serial in the
		// cell either way.
		"m/d", "mm-dd",
	}
}

type logger struct{}

func bufferedLog() (*logger, func())      { return &logger{}, func() {} }
func limits(*logger) func()               { return func() {} }
func writeError(*strings.Builder, string) {}
func cloudMode() bool                     { return false }

// Run starts the server. From caddy: the comment is the why of one call
// and the defer that undoes it; there is nothing to extract.
func Run() {
	_ = 0
	// set up buffered logging for early startup // want `body-why: comment in a function body is 5 lines, limit 3: it sits above one statement, where there is nothing to extract: trim it to the why of that statement, the constraint or invariant it keeps, and cut what narrates it; what is true of every call of bufferedLog goes to bufferedLog's doc comment, or exempt`
	// so that we can hold onto logs until after
	// the config is loaded (or fails to load)
	// so that we can write the logs to the user's
	// configured output.
	log, flush := bufferedLog()
	defer flush()

	undo := limits(log)
	undo()
}

// Put refuses user fields in cloud mode. From radar: a long why above one
// guard; the guard is no unit to name.
func Put(w *strings.Builder, theme string) {
	_ = w
	// Under cloud mode, reject writes to user-scoped fields. The intercept // want `body-why: comment in a function body is 5 lines, limit 3: it sits above one statement`
	// layer splits the PUT before forwarding; this is a defense-in-depth
	// check so a raw call that bypasses the intercept does not silently
	// succeed and mutate a cluster-shared settings file for one user.
	// It answers 400 rather than dropping the fields.
	if cloudMode() && theme != "" {
		writeError(w, "theme is managed by the cloud")
		return
	}
	w.WriteString(theme)
}

type upstream struct{ dynamic, host bool }

func (u *upstream) fillDynamicHost() { u.host = true }
func (u *upstream) fillHost()        { u.host = true }

// From caddy: the comment opening an undocumented function explains only
// the branch below it, so it is that branch's why, not the function's doc.
func provision(u *upstream, dynamic bool) bool {
	// create or get the host representation for this upstream; dynamic // want `body-why: comment in a function body is 4 lines, limit 3: it sits above lines too few, or too tied to the code around them, to be a function: trim it to their why, .*; what a caller of provision needs goes to its doc comment`
	// upstreams are tracked in a separate map with last-seen timestamps
	// so their health state persists across requests without being
	// reference-counted (and thus discarded between requests).
	if dynamic {
		u.fillDynamicHost()
	} else {
		u.fillHost()
	}
	u.dynamic = dynamic
	return u.host
}

func moveState() bool          { return true }
func loadSettings() (int, int) { return 0, 0 }

// From magpie: the comment says why two reads run in their order, the why
// of the lines below it.
func privacyState() (bool, int) {
	// The move's state goes first, and the folder comes from the settings // want `body-why: comment in a function body is 4 lines, .*; what is true of every call of moveState goes to moveState's doc comment`
	// read after it: a move saves the new folder before it says it is
	// done, so done means the folder read after is the new one. Read the
	// other way, a move ending in between said done with the old folder.
	moving := moveState()
	folder, _ := loadSettings()
	if !moving {
		folder++
	}
	return moving, folder
}

// From magpie: "the old version" is a value the code reads, not history.
func refuseDowngrade(installed, wanted int) error {
	// The package manager's database records the old version until the // want `body-why: comment in a function body is 4 lines`
	// new one is installed, so a downgrade read from it would compare
	// against what is about to go: refuse it here, where both are known,
	// rather than after the swap.
	if wanted < installed {
		return errors.New("downgrade")
	}
	installed = wanted
	return nil
}

type mediaSend struct{ Kind, Title string }

func sendMedia(m mediaSend) error { return nil }

func outcome(err error) int { return 0 }

// From multica: one call and the return of its result; the comment is the
// why of that call, with nothing to extract.
func deliver(kind, name string) (int, error) {
	if kind == "" {
		return 0, nil
	}
	// Video is the only kind with fields beyond the media id, and both are // want `body-why: comment in a function body is 4 lines, limit 3: it sits above one statement`
	// required. The file's own name is what there is to say about it: the
	// attachment row carries no caption and the agent's words are already
	// in the message above.
	err := sendMedia(mediaSend{
		Kind:  kind,
		Title: name,
	})
	return outcome(err), err
}
