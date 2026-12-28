// Example client keeps one official SDK session alive for detached review.
// It is a terminal client, never a command runner exposed to MCP.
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
	"strconv"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	server := flag.String("server", "", "absolute path to the trusted server executable")
	config := flag.String("config", "", "trusted profile")
	kube := flag.String("kubeconfig", "", "trusted static kubeconfig")
	offline := flag.Bool("offline", false, "cluster-free server")
	cli := flag.String("cli", "", "pinned kubectl-iacstack path")
	workflow := flag.String("workflow", "", "one public workflow YAML")
	tf := flag.String("terraform-runner", "", "reviewed Terraform runner image digest")
	tofu := flag.String("opentofu-runner", "", "reviewed OpenTofu runner image digest")
	gate := flag.Bool("runner-gate-v121", false, "all enrolled runners include Gate v1.2.1")
	flag.Parse()
	if !filepath.IsAbs(*server) || flag.NArg() != 0 || (!*offline && (!filepath.IsAbs(*config) || !filepath.IsAbs(*kube) || *cli != "" || *workflow != "" || *tf != "" || *tofu != "" || *gate)) || (*offline && (*config != "" || *kube != "")) {
		flag.Usage()
		os.Exit(2)
	}
	cmd := exec.Command(*server, "-config", *config, "-kubeconfig", *kube)
	if *offline {
		cmd = exec.Command(*server, "-offline", "-cli", *cli, "-workflow", *workflow, "-terraform-runner", *tf, "-opentofu-runner", *tofu, "-runner-gate-v121="+strconv.FormatBool(*gate))
	}
	cmd.Env = []string{"LANG=C"}
	cmd.Stderr = os.Stderr
	ctx := context.Background()
	c := mcp.NewClient(&mcp.Implementation{Name: "stack-console", Version: "1"}, nil)
	session, e := c.Connect(ctx, &mcp.CommandTransport{Command: cmd}, &mcp.ClientSessionOptions{ProtocolVersion: "2025-11-25"})
	if e != nil {
		fmt.Fprintln(os.Stderr, "Cannot start server")
		os.Exit(1)
	}
	defer session.Close()
	list, e := session.ListTools(ctx, nil)
	if e != nil {
		fmt.Fprintln(os.Stderr, "Discovery failed")
		return
	}
	for _, tool := range list.Tools {
		fmt.Fprintln(os.Stderr, tool.Name)
	}
	fmt.Fprintln(os.Stderr, `Enter one JSON call per line, e.g. {"name":"capabilities","arguments":{}}. EOF closes this session.`)
	in := bufio.NewScanner(os.Stdin)
	out := json.NewEncoder(os.Stdout)
	for in.Scan() {
		var q struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if json.Unmarshal(in.Bytes(), &q) != nil || q.Name == "" {
			fmt.Fprintln(os.Stderr, "Invalid JSON call")
			continue
		}
		call, cancel := context.WithTimeout(ctx, 20*time.Second)
		if q.Name == "local_read_checks" {
			out.Encode(readChecks(call, q.Arguments, session.CallTool))
			cancel()
			continue
		}
		r, e := session.CallTool(call, &mcp.CallToolParams{Name: q.Name, Arguments: q.Arguments})
		cancel()
		switch {
		case e != nil:
			fmt.Fprintln(os.Stderr, "Protocol or input error. Check status before any new submission.")
		case r.IsError:
			out.Encode(r.Content)
		default:
			out.Encode(r.StructuredContent)
		}
	}
}
