package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/iacstack/iacstack-mcp/stack/internal/stack"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"io"
	"k8s.io/klog/v2"
	"log"
	"os"
)

func run() error {
	config := flag.String("config", "", "trusted JSON profile")
	kube := flag.String("kubeconfig", "", "explicit static kubeconfig")
	offline := flag.Bool("offline", false, "cluster-free authoring and reference tools")
	cli := flag.String("cli", "", "absolute path to pinned kubectl-iacstack (offline only)")
	workflow := flag.String("workflow", "", "one existing public workflow YAML (offline only)")
	var runners stack.RunnerPins
	runners.Flags(flag.CommandLine)
	flag.Parse()
	if *offline {
		if *config != "" || *kube != "" || flag.NArg() != 0 {
			return stack.Invalid
		}
		m, err := stack.Offline(*cli, *workflow, runners)
		if err != nil {
			return err
		}
		return m.Run(context.Background(), &mcp.StdioTransport{MaxLineLength: 64 << 10})
	}
	if *cli != "" || *workflow != "" || runners != (stack.RunnerPins{}) {
		return stack.Invalid
	}
	b, err := os.ReadFile(*config)
	if err != nil || len(b) > 65536 || flag.NArg() != 0 {
		return stack.Invalid
	}
	var c stack.Config
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if dec.Decode(&c) != nil || dec.Decode(new(any)) != io.EOF {
		return stack.Invalid
	}
	s, e := stack.New(c, *kube)
	if e != nil {
		return e
	}
	return s.Server().Run(context.Background(), &mcp.StdioTransport{MaxLineLength: 64 << 10})
}
func main() {
	log.SetFlags(log.LstdFlags | log.LUTC)
	klog.LogToStderr(false)
	klog.SetOutput(io.Discard)
	if run() != nil {
		fmt.Fprintln(os.Stderr, "iacstack-mcp: check offline options and CLI pin or static cluster profile, and stdio transport")
		os.Exit(1)
	}
}
