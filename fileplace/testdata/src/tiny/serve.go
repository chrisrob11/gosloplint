package tiny

// newServeCmd is a subcommand in its own file, as cobra lays them out.
func newServeCmd() *Command { return &Command{Use: "serve"} }
