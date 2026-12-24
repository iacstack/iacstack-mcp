package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/iacstack/iacstack-mcp/policy-gate/internal/gate"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func run() error {
	flags := flag.NewFlagSet("iac-policy-gate-mcp", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	file := flags.String("config", "", "absolute path to the trusted local profile")
	if flags.Parse(os.Args[1:]) != nil || flags.NArg() != 0 {
		return flag.ErrHelp
	}
	cfg, e := gate.Load(*file)
	if e != nil {
		return e
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	s, e := gate.New(ctx, cfg)
	if e != nil {
		return e
	}
	defer s.Close()
	return s.Server().Run(ctx, &mcp.StdioTransport{MaxLineLength: 64 << 10})
}
func main() {
	log.SetOutput(io.Discard)
	if run() != nil {
		fmt.Fprintln(os.Stderr, "iac-policy-gate-mcp: check -config, local pins, permissions and stdio transport")
		os.Exit(1)
	}
}
