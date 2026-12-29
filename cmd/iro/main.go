// Command iro does five everyday jobs to videos and pictures.
package main

import (
	"context"
	"os"

	"github.com/charmbracelet/fang"

	"github.com/saral-gupta7/iro/internal/cli"
)

// Set by the linker: -ldflags "-X main.version=v1.2.3 -X main.commit=abc123".
var (
	version = ""
	commit  = ""
)

func main() {
	var opts []fang.Option
	if version != "" {
		opts = append(opts, fang.WithVersion(version))
	}
	if commit != "" {
		opts = append(opts, fang.WithCommit(commit))
	}
	if err := fang.Execute(context.Background(), cli.NewRoot(), opts...); err != nil {
		os.Exit(1)
	}
}
