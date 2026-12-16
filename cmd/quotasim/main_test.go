package main

import (
	"errors"
	"testing"

	"quotasim/internal/cli"
)

func TestExitCodeMapping(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want int
	}{
		{"success", nil, 0},
		{"plain error", errors.New("bad config"), 1},
		{"exit 1", &cli.ExitError{Code: 1, Err: errors.New("bad config")}, 1},
		{"exit 2 no feasible setup", &cli.ExitError{Code: 2, Err: errors.New("no feasible setup")}, 2},
		{"wrapped exit 2", errors.Join(errors.New("context"), &cli.ExitError{Code: 2}), 2},
		{"zero code falls back to 1", &cli.ExitError{Code: 0}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := exitCode(tc.err); got != tc.want {
				t.Errorf("exitCode(%v) = %d, want %d", tc.err, got, tc.want)
			}
		})
	}
}
