// Package gitlog reads a repository's change history through the git
// command line, and counts how often items change together. It is ported
// from codepulse's internal/ingest (git.go and cochange.go at
// 985671b07b7672667614523a4bf67a2c3d3095ab): the record-separator log
// format, the numstat parsing and the co-change graph, cut to what
// `gosloplint exp history` uses.
package gitlog

import (
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Commit is one non-merge commit and the lines it changed per file.
type Commit struct {
	Hash  string
	Date  time.Time
	Files []DiffStat
}

// DiffStat is one file's added and deleted lines in a commit. A binary
// file counts 0 and 0.
type DiffStat struct {
	// File is relative to the directory the log ran in.
	File      string
	Additions int
	Deletions int
}

// Options selects the commits Log reads.
type Options struct {
	// Rev is the revision whose history is walked; "" is HEAD.
	Rev string
	// Since is any date git's --since accepts, such as "180 days ago" or
	// "2024-03-01"; "" reads the whole history.
	Since string
}

const (
	recordSep   = "\x1e"
	fieldSep    = "\x1f"
	endOfFields = "\x1d"
)

// Log is the non-merge commits reachable from opts.Rev that change files
// under dir, newest first, with each file's numstat. Paths are relative to
// dir and outside changes are left out. A rename counts as a deletion and
// an addition, so both paths are real.
func Log(dir string, opts Options) ([]Commit, error) {
	rev := opts.Rev
	if rev == "" {
		rev = "HEAD"
	}
	args := []string{
		"log", "--no-merges", "--no-renames", "--relative", "--numstat",
		"--format=" + recordSep + "%H" + fieldSep + "%aI" + endOfFields,
	}
	if opts.Since != "" {
		args = append(args, "--since="+opts.Since)
	}
	args = append(args, rev, "--", ".")
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && len(ee.Stderr) > 0 {
			return nil, fmt.Errorf("git log: %w: %s", err, strings.TrimSpace(string(ee.Stderr)))
		}
		return nil, fmt.Errorf("git log: %w", err)
	}
	return parseLog(string(out)), nil
}

// parseLog splits git log output in Log's format into commits.
func parseLog(raw string) []Commit {
	var commits []Commit
	for _, rec := range strings.Split(raw, recordSep) {
		head, stats, ok := strings.Cut(rec, endOfFields)
		if !ok {
			continue
		}
		hash, date, _ := strings.Cut(head, fieldSep)
		c := Commit{Hash: hash}
		c.Date, _ = time.Parse(time.RFC3339, date)
		c.Files = parseNumstat(stats)
		commits = append(commits, c)
	}
	return commits
}

// parseNumstat is the files of numstat lines, "added\tdeleted\tpath"; a
// binary file's "-" counts 0.
func parseNumstat(s string) []DiffStat {
	var stats []DiffStat
	for _, line := range strings.Split(s, "\n") {
		fields := strings.SplitN(line, "\t", 3)
		if len(fields) < 3 {
			continue
		}
		add, _ := strconv.Atoi(fields[0])
		del, _ := strconv.Atoi(fields[1])
		stats = append(stats, DiffStat{File: fields[2], Additions: add, Deletions: del})
	}
	return stats
}
