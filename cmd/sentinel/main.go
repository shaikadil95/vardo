package main

import (
	"os"

	"github.com/vardotech/sentinel/internal/infra/cli"
)

func main() {
	if err := cli.Execute(); err != nil {
		os.Exit(1)
	}
}
