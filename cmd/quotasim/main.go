package main

import (
	"errors"
	"os"

	"quotasim/internal/cli"
)

func main() {
	if code := exitCode(cli.Execute()); code != 0 {
		os.Exit(code)
	}
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var exitErr *cli.ExitError
	if errors.As(err, &exitErr) && exitErr.Code != 0 {
		return exitErr.Code
	}
	return 1
}
