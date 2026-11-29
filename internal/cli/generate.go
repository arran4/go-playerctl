package cli

//go:generate sh -c "cd ../.. && (command -v gosubc >/dev/null 2>&1 && gosubc generate --config gosubc.mdc || go run github.com/arran4/go-subcommand/cmd/gosubc@v0.0.34 generate --config gosubc.mdc)"
//go:generate md2man -in ../../doc/playerctl-go.1.md -out ../../doc/goplayerctl.1
