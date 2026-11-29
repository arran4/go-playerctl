package main

import (
	"io"

	"github.com/arran4/go-playerctl/internal/cli"
	"github.com/arran4/go-playerctl/pkg/playerctl"
)

type cliOptions = cli.CLIOptions
type MockPlayer = cli.MockPlayer

var (
	selectInstances = cli.SelectInstances
	queryOutput     = cli.QueryOutput
)

func run(args []string, stdout, stderr io.Writer, ops ...any) int {
	cli.SetBuildInfo(version, commit, date)
	rt := &cli.Runtime{
		Stdout: stdout,
		Stderr: stderr,
	}
	for _, op := range ops {
		if ex, ok := op.(cli.FollowExecutor); ok {
			rt.FollowExecutor = ex
		}
	}
	root, err := NewRootWithOptions("goplayerctl", version, commit, date, RootOptions{
		IO: CommandIO{
			Stdout: stdout,
			Stderr: stderr,
		},
		Runtime: rt,
	})
	if err == nil {
		err = root.Execute(args)
	}
	generatedRenderError(stderr, err)
	return generatedExitCode(err)
}

func testNewPlayerManager(source playerctl.Source) (*playerctl.PlayerManager, error) {
	return cli.NewPlayerManager(source)
}
