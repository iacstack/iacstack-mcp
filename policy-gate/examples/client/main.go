// Command gate-console is a local line-oriented client for one MCP session.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	server := flag.String("server", "", "absolute path to iac-policy-gate-mcp")
	config := flag.String("config", "", "absolute path to a private profile")
	flag.Parse()
	if !filepath.IsAbs(*server) || !filepath.IsAbs(*config) || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	cmd := exec.Command(*server, "-config", *config)
	cmd.Env = []string{"LANG=C"}
	ctx := context.Background()
	c := mcp.NewClient(&mcp.Implementation{Name: "gate-console", Version: "1"}, nil)
	session, e := c.Connect(ctx, &mcp.CommandTransport{Command: cmd}, &mcp.ClientSessionOptions{ProtocolVersion: "2025-11-25"})
	if e != nil {
		fmt.Fprintln(os.Stderr, "Check the server and profile")
		os.Exit(1)
	}
	defer session.Close()
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		var q struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if json.Unmarshal(in.Bytes(), &q) != nil || q.Name == "" {
			fmt.Fprintln(os.Stderr, "Invalid call")
			continue
		}
		ctx, cancel := context.WithTimeout(ctx, 32*time.Second)
		result, e := session.CallTool(ctx, &mcp.CallToolParams{Name: q.Name, Arguments: q.Arguments})
		cancel()
		if e != nil {
			fmt.Fprintln(os.Stderr, "Protocol or input error")
			continue
		}
		if result.IsError {
			json.NewEncoder(os.Stdout).Encode(result.Content)
			continue
		}
		json.NewEncoder(os.Stdout).Encode(result.StructuredContent)
	}
}
