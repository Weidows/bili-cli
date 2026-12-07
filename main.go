package main

import (
	"os"

	"github.com/weidows/bili-cli/internal/cli"
)

func main() {
	os.Exit(cli.Execute())
}
