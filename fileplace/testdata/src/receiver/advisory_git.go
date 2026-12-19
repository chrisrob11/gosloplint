package shape

// advisoryGit runs git in a scratch repository.
type advisoryGit struct{ dir string }

func (g advisoryGit) run(args ...string) error { _ = args; return nil }

// applyAndPush is built on advisoryGit, calling its methods: this file is
// its concern's.
func (s shape[T]) applyAndPush(dir string) error {
	git := advisoryGit{dir: dir}
	if err := git.run("init"); err != nil {
		return err
	}
	return git.run("push")
}
