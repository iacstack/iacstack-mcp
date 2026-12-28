package main

import (
	"context"
	"encoding/json"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type receipt struct {
	Name string `json:"name"`
	UID  string `json:"uid"`
}
type checkRead struct {
	State    string `json:"state"`
	Terminal bool   `json:"terminalObserved"`
	Request  *struct {
		receipt
		Observed bool    `json:"controllerObserved"`
		Reason   string  `json:"reason"`
		Phase    string  `json:"phase"`
		Stack    receipt `json:"stack"`
	} `json:"request"`
}
type summary struct {
	Index  int      `json:"index"`
	State  string   `json:"state"`
	Stack  *receipt `json:"stack,omitempty"`
	Reason string   `json:"reason,omitempty"`
}

type callTool func(context.Context, *mcp.CallToolParams) (*mcp.CallToolResult, error)

// Aggregate existing, independently reviewed receipts in input order.
// Unavailable rows reveal only the caller's own position.
func readChecks(ctx context.Context, args map[string]any, call callTool) []summary {
	raw, _ := json.Marshal(args["receipts"])
	var refs []receipt
	if len(args) != 1 || json.Unmarshal(raw, &refs) != nil || len(refs) < 1 || len(refs) > 20 {
		return nil
	}
	result := make([]summary, len(refs))
	seen := map[receipt]summary{}
	for i, ref := range refs {
		result[i] = summary{Index: i, State: "Unknown"}
		if old, ok := seen[ref]; ok {
			old.Index = i
			result[i] = old
			continue
		}
		seen[ref] = result[i]
		if ref.Name == "" || ref.UID == "" || ctx.Err() != nil {
			continue
		}
		r, e := call(ctx, &mcp.CallToolParams{Name: "get_operation_result", Arguments: map[string]any{"kind": "check", "name": ref.Name, "uid": ref.UID}})
		if e != nil || r == nil || r.IsError {
			continue
		}
		data, e := json.Marshal(r.StructuredContent)
		var v checkRead
		if e != nil || json.Unmarshal(data, &v) != nil || v.Request == nil || v.Request.receipt != ref || !v.Request.Observed || v.Request.Phase != v.State || v.Request.Stack.Name == "" || v.Request.Stack.UID == "" {
			continue
		}
		switch v.State {
		case "Waiting", "Running":
			if v.Terminal {
				continue
			}
		case "Succeeded", "Failed", "Rejected", "Blocked":
			if !v.Terminal {
				continue
			}
		default:
			continue
		}
		result[i].State = v.State
		result[i].Stack = &v.Request.Stack
		result[i].Reason = v.Request.Reason
		seen[ref] = result[i]
	}
	return result
}
