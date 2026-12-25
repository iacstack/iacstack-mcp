package main

import (
	"context"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"testing"
)

func TestReadsOnly(t *testing.T) {
	count := 0
	call := func(_ context.Context, p *mcp.CallToolParams) (*mcp.CallToolResult, error) {
		count++
		if p.Name != "get_operation_result" || p.Arguments.(map[string]any)["kind"] != "check" {
			t.Fatal("unexpected call")
		}
		if count == 2 {
			return &mcp.CallToolResult{IsError: true}, nil
		}
		return &mcp.CallToolResult{StructuredContent: map[string]any{"state": "Succeeded", "terminalObserved": true, "request": map[string]any{"name": "first", "uid": "one", "phase": "Succeeded", "reason": "NoChanges", "controllerObserved": true, "stack": receipt{"web", "visible"}}}}, nil
	}
	rows := readChecks(t.Context(), map[string]any{"receipts": []receipt{{"first", "one"}, {"second", "two"}, {"first", "one"}, {"third", "three"}}}, call)
	if len(rows) != 4 || count != 3 || rows[0].State != "Succeeded" || rows[1].Stack != nil || rows[2].Index != 2 || rows[2].Reason != "NoChanges" || rows[3].State != "Unknown" {
		t.Fatal(rows, count)
	}
}
