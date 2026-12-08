package gitlog

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// repo is a git repository in a temp dir whose commits carry fixed dates.
type repo struct {
	t   *testing.T
	dir string
}

func newRepo(t *testing.T) *repo {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not on PATH")
	}
	r := &repo{t: t, dir: t.TempDir()}
	r.git("2024-01-01T00:00:00Z", "init", "-q", "-b", "main")
	return r
}

// git runs git in the repo with author and committer dated date.
func (r *repo) git(date string, args ...string) string {
	r.t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = r.dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE="+date, "GIT_COMMITTER_DATE="+date,
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// commit writes files, path to content, and commits them all at date.
func (r *repo) commit(date string, files map[string]string) string {
	r.t.Helper()
	for path, content := range files {
		file := filepath.Join(r.dir, path)
		if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
			r.t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			r.t.Fatal(err)
		}
	}
	r.git(date, "add", "-A")
	r.git(date, "commit", "-q", "-m", "c")
	return r.head()
}

func (r *repo) head() string {
	r.t.Helper()
	out := r.git("2024-01-01T00:00:00Z", "rev-parse", "HEAD")
	return out[:len(out)-1]
}

func hashes(commits []Commit) []string {
	var out []string
	for _, c := range commits {
		out = append(out, c.Hash)
	}
	return out
}

func TestLog(t *testing.T) {
	r := newRepo(t)
	old := r.commit("2023-06-01T00:00:00Z", map[string]string{"x.go": "a\n"})
	first := r.commit("2024-02-01T00:00:00Z", map[string]string{"x.go": "a\nb\nc\n", "sub/y.go": "y\n", "bin.dat": "\x00\x01"})
	r.git("2024-02-02T00:00:00Z", "checkout", "-q", "-b", "side")
	side := r.commit("2024-02-03T00:00:00Z", map[string]string{"sub/z.go": "z\n"})
	r.git("2024-02-04T00:00:00Z", "checkout", "-q", "main")
	last := r.commit("2024-02-05T00:00:00Z", map[string]string{"x.go": "c\n"})
	r.git("2024-02-06T00:00:00Z", "merge", "-q", "--no-ff", "-m", "merge", "side")
	merge := r.head()

	all, err := Log(r.dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got := hashes(all); slices.Contains(got, merge) || len(got) != 4 {
		t.Errorf("Log, the whole history = %v, want the 4 non-merge commits, not the merge %s", got, merge)
	}

	in, err := Log(r.dir, Options{Since: "2024-01-01", Rev: "main"})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := hashes(in), []string{last, side, first}; !slices.Equal(got, want) {
		t.Errorf("Log since 2024-01-01 = %v, want %v (not %s, before the window)", got, want, old)
	}
	if want := time.Date(2024, 2, 5, 0, 0, 0, 0, time.UTC); !in[0].Date.Equal(want) {
		t.Errorf("date = %v, want %v", in[0].Date, want)
	}
	want := []DiffStat{{File: "bin.dat"}, {File: "sub/y.go", Additions: 1}, {File: "x.go", Additions: 2}}
	if got := in[2].Files; !slices.Equal(got, want) {
		t.Errorf("files of the first commit = %+v, want %+v", got, want)
	}

	sub, err := Log(filepath.Join(r.dir, "sub"), Options{Rev: side})
	if err != nil {
		t.Fatal(err)
	}
	if len(sub) != 2 || sub[0].Hash != side || !slices.Equal(sub[0].Files, []DiffStat{{File: "z.go", Additions: 1}}) {
		t.Errorf("Log in sub at side = %+v, want side's and first's commits, paths relative to sub", sub)
	}

	if _, err := Log(r.dir, Options{Rev: "no-such-rev"}); err == nil {
		t.Error("Log at a missing revision succeeded")
	}
}

func TestParseLog(t *testing.T) {
	raw := recordSep + "h1" + fieldSep + "2024-03-01T10:00:00+02:00" + endOfFields + "\n\n1\t2\ta.go\n-\t-\tb.png\nbad line\n" +
		recordSep + "no end of fields" +
		recordSep + "h2" + fieldSep + "2024-02-01T00:00:00Z" + endOfFields + "\n"
	got := parseLog(raw)
	if len(got) != 2 || got[0].Hash != "h1" || got[1].Hash != "h2" || len(got[1].Files) != 0 {
		t.Fatalf("parseLog = %+v, want h1 and h2, h2 with no files", got)
	}
	if want := time.Date(2024, 3, 1, 8, 0, 0, 0, time.UTC); !got[0].Date.Equal(want) {
		t.Errorf("date = %v, want %v", got[0].Date, want)
	}
	if want := []DiffStat{{File: "a.go", Additions: 1, Deletions: 2}, {File: "b.png"}}; !slices.Equal(got[0].Files, want) {
		t.Errorf("files = %+v, want %+v", got[0].Files, want)
	}
}
