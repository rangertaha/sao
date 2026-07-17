package main

import (
	"context"
	"log"
	"os"

	saocli "github.com/rangertaha/sao/internal/cli"
)

// osExit is a seam so tests can observe the exit code.
var osExit = os.Exit

func main() {
	osExit(run(os.Args))
}

func run(args []string) int {
	app := saocli.NewApp()
	if err := app.Run(context.Background(), args); err != nil {
		log.Printf("sao: %v", err)
		return 1
	}
	return 0
}
