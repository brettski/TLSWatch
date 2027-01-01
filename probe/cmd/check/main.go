// SPDX-License-Identifier: AGPL-3.0-only

// Command check prints the TLS certificate served by every address behind a
// hostname, as JSON.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"runtime/debug"

	"github.com/brettski/tlswatch/probe/internal/check"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: check hostname")
		os.Exit(2)
	}
	if err := run(os.Args[1]); err != nil {
		fmt.Fprintln(os.Stderr, "check:", err)
		if errors.Is(err, check.ErrInvalidHostname) || errors.Is(err, check.ErrReservedHostname) {
			os.Exit(2)
		}
		os.Exit(1)
	}
}

func run(host string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	checker, err := check.New("local", version())
	if err != nil {
		return err
	}
	result, err := checker.Check(ctx, check.Request{Hostname: host, Port: 443, Protocol: "tls"})
	if err != nil {
		return err
	}
	out := json.NewEncoder(os.Stdout)
	out.SetIndent("", "  ")
	return out.Encode(result)
}

func version() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		return info.Main.Version
	}
	return "unknown"
}
