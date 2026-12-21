package main

import (
	"os"

	"github.com/ParallaxNorth/relik/internal/cli"
)

func main() {
	os.Exit(cli.Execute())
}
