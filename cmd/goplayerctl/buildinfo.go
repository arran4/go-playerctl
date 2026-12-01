package main

import "github.com/arran4/go-playerctl/internal/cli"

func init() {
	cli.SetBuildInfo(version, commit, date)
}
