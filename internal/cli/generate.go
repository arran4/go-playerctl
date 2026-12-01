package cli

//go:generate sh -c "cd ../.. && ${GOSUBC:-go run github.com/arran4/go-subcommand/cmd/gosubc@v0.0.35} generate --config gosubc.mdc"
//go:generate md2man -in ../../doc/playerctl-go.1.md -out ../../doc/goplayerctl.1
