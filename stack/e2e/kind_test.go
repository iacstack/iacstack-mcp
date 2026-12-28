package e2e

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/iacstack/iacstack-mcp/stack/internal/stack"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type M = map[string]any
type client struct {
	*testing.T
	*mcp.ClientSession
}

func (c client) call(tool string, q any, deny bool) M {
	c.Helper()
	result, e := c.CallTool(c.Context(), &mcp.CallToolParams{Name: tool, Arguments: q})
	if deny {
		if e == nil && !result.IsError {
			c.Fatalf("%s unexpectedly allowed", tool)
		}
		return nil
	}
	if e != nil {
		c.Fatalf("%s protocol error %v", tool, e)
	}
	if result.IsError {
		c.Fatalf("%s: %s", tool, result.Content[0].(*mcp.TextContent).Text)
	}
	raw, _ := json.Marshal(result.StructuredContent)
	for _, forbidden := range []string{"actionDigest", "authorization-request", "execution-binding", "runtimeOverrides", "serviceAccountToken", "access_token", "tfstate"} {
		if strings.Contains(string(raw), forbidden) {
			c.Fatalf("unsafe %s output", tool)
		}
	}
	var msg struct {
		Data M `json:"data"`
	}
	if json.Unmarshal(raw, &msg) != nil || msg.Data == nil {
		c.Fatal("missing structured reply")
	}
	return msg.Data
}
func (c client) tools() []string {
	out, e := c.ListTools(c.Context(), nil)
	if e != nil {
		c.Fatal(e)
	}
	var names []string
	for _, t := range out.Tools {
		names = append(names, t.Name)
	}
	return names
}
func (c client) confirm(key ed25519.PrivateKey, p M) stack.Confirmation {
	c.Helper()
	r := c.call("prepare_operation", p, false)
	b, e := base64.RawURLEncoding.DecodeString(r["ticket"].(string))
	if e != nil {
		c.Fatal(e)
	}
	var v stack.Review
	if json.Unmarshal(b, &v) != nil || v.Target.Name != "local-day2" || v.Namespace != "day2-operations" || v.Proposal.Kind != p["kind"] || v.Principal != "system:serviceaccount:day2-operations:operator" {
		c.Fatal("incorrect ticket")
	}
	// Test-only signer simulates a separate reviewer. Never part of the server.
	return stack.Confirmation{Nonce: v.Nonce, Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(key, b))}
}
func (c client) wait(ref any, want string) M {
	c.Helper()
	last := ""
	for range 100 {
		v := c.call("get_operation_result", ref, false)
		if state := v["state"].(string); state != last {
			c.Log("recorded", state)
			last = state
		}
		if v["terminalObserved"] == true {
			if last != want {
				c.Fatalf("got %s, want %s", last, want)
			}
			return v
		}
		time.Sleep(3 * time.Second)
	}
	c.Fatalf("no terminal observation, last %s", last)
	return nil
}
func TestKind(t *testing.T) {
	dir := os.Getenv("STACK_MCP_KIND")
	if dir == "" {
		t.Skip("run e2e/kind.sh")
	}
	read := func(n string) string {
		b, e := os.ReadFile(filepath.Join(dir, n))
		if e != nil {
			t.Fatal(e)
		}
		return strings.TrimSpace(string(b))
	}
	pub, key, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	der, _ := x509.MarshalPKIXPublicKey(pub)
	const team = "day2-operations"
	const target = "local-day2"
	const reviewer = "stack-lab"
	grant := stack.Grant{UID: read("stack-uid"), Generation: 1, Reconcile: true, Run: true, Impact: "May update the enrolled local ConfigMap", Overrides: map[string][]string{"instance_id": {"local-a"}, "operation": {"install", "verify"}}}
	grant.Retry = true
	ops := &stack.Operations{Client: reviewer, ClientVersion: "1", Ledger: t.TempDir(), Reviewer: base64.StdEncoding.EncodeToString(der), Username: "system:serviceaccount:day2-operations:operator", UserUID: read("uid"), Targets: map[string]stack.Grant{target: grant}}
	start := func(ns, user, clientName string, opt *stack.Operations) client {
		t.Helper()
		profile := stack.Config{Cluster: "kind-lab", Context: "lab", Namespace: ns, WorkflowNamespace: team, Logs: true, Artifacts: []string{"policy-report"}, Operations: opt}
		if os.Getenv("STACK_MCP_085") == dir {
			profile.ControllerVersion = "v0.8.5"
		}
		// A development pin alone must never unlock retry on the released API.
		if os.Getenv("STACK_MCP_RETRY_KIND") == "" {
			profile.RetryContract = candidate
		}
		b, _ := json.Marshal(profile)
		path := filepath.Join(t.TempDir(), "profile.json")
		if e := os.WriteFile(path, b, 0600); e != nil {
			t.Fatal(e)
		}
		cmd := exec.Command(filepath.Join(dir, "bin/iacstack-mcp"), "-config", path, "-kubeconfig", filepath.Join(dir, user+".kube"))
		cmd.Env = []string{"LANG=C"} // no ambient cluster, cloud or admin environment
		session, e := mcp.NewClient(&mcp.Implementation{Name: clientName, Version: "1"}, nil).Connect(t.Context(), &mcp.CommandTransport{Command: cmd}, &mcp.ClientSessionOptions{ProtocolVersion: "2025-11-25"})
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { session.Close() })
		return client{t, session}
	}
	for _, user := range []string{"operator", "reader"} {
		c := start("graph", user, "read", nil)
		g := c.call("get_stack_dependencies", M{"name": "ansible"}, false)
		raw, _ := json.Marshal(g)
		if !strings.Contains(string(raw), "DependencyBlocked") {
			t.Fatal("expected controller hold")
		}
		if user == "reader" {
			if strings.Contains(string(raw), "network") || len(g["nodes"].([]any)) != 2 || g["partial"] == nil {
				t.Fatal("hidden dependency exposed")
			}
			c.call("get_stack_status", M{"name": "network"}, true)
			c.call("list_stacks", M{}, true)
			c.call("get_stack_status", M{"name": "ansible", "namespace": team}, true)
		} else {
			if len(g["nodes"].([]any)) != 3 || len(g["edges"].([]any)) != 2 || !strings.Contains(string(raw), "Suspended") {
				t.Fatal("missing chain")
			}
			f := c.call("list_stacks", M{"limit": 2}, false)
			if len(f["items"].([]any)) != 2 || len(c.call("list_stacks", M{"limit": 2, "cursor": f["next"]}, false)["items"].([]any)) != 1 {
				t.Fatal("paging")
			}
		}
	}
	t.Log("real dependency hold, paging and partial graph passed")
	blind := start(team, "operator", "untrusted", ops)
	if slices.Contains(blind.tools(), "request_run") {
		t.Fatal("unknown client")
	}
	c := start(team, "operator", reviewer, ops)
	if !slices.Contains(c.tools(), "request_run") {
		t.Fatal("operations disabled")
	}
	for _, tool := range []string{"request_retry", "approve", "patch", "exec", "read_secret", "get_state"} {
		c.call(tool, M{}, true)
	}
	if c.call("capabilities", M{}, false)["manualRetry"] != "Unsupported" {
		t.Fatal("unsafe retry")
	}
	get := func() M { return c.call("get_stack_status", M{"name": target}, false) }
	before := get()
	compareCLI(t, dir, before)
	c.call("request_run", M{"confirmed": true}, true)
	c.call("prepare_operation", M{"kind": "run", "stack": "elsewhere", "requestName": "bad"}, true)
	c.call("prepare_operation", M{"kind": "run", "stack": target, "requestName": "bad", "overrides": M{"instance_id": "local-b"}}, true)
	c.call("prepare_operation", M{"kind": "run", "stack": target, "requestName": "bad", "overrides": M{"backend": "other"}}, true)
	proposal := M{"kind": "run", "stack": target, "requestName": "event-install", "overrides": M{"instance_id": "local-a", "operation": "install"}}
	signed := c.confirm(key, proposal)
	c.call("request_run", M{"nonce": signed.Nonce, "signature": "forged"}, true)
	result := c.call("request_run", signed, false)
	c.call("request_run", signed, true)
	c.wait(result["reference"], "Succeeded")
	if prev := c.call("request_run", c.confirm(key, proposal), false); prev["submission"] != "Existing" {
		t.Fatal("not idempotent")
	}
	proposal["overrides"] = M{"operation": "verify"}
	c.call("request_run", c.confirm(key, proposal), true)
	current := get()
	compareCLI(t, dir, current)
	a := current["execution"].(M)
	ev := M{"name": target, "sequence": a["sequence"], "workflowUID": a["workflow"].(M)["uid"]}
	steps := c.call("get_execution_steps", ev, false)
	if c.call("get_policy_summary", ev, false)["decision"] != "Unknown" {
		t.Fatal("unproven policy")
	}
	var found bool
	for _, v := range steps["items"].([]any) {
		step := v.(M)
		if step["type"] == "Pod" && step["phase"] == "Succeeded" {
			ev["node"] = step["id"]
			found = true
			break
		}
	}
	if !found {
		t.Fatal("no completed pod")
	}
	c.call("list_artifact_refs", ev, false)
	c.call("get_execution_logs", ev, false)
	start(team, "reader", "read", nil).call("get_execution_logs", ev, true)
	t.Log("workflow, steps, artifact metadata and logs RBAC passed")
	slot := current["request"].(M)
	reconcile := M{"kind": "reconcile", "stack": target, "slotUID": slot["uid"], "previousSequence": slot["sequence"]}
	signed = c.confirm(key, reconcile)
	submitted := c.call("request_reconciliation", signed, false)
	c.call("request_reconciliation", signed, true)
	c.call("prepare_operation", reconcile, true)
	c.wait(submitted["reference"], "Succeeded")
	proposal["requestName"] = "event-verify"
	verify := c.call("request_run", c.confirm(key, proposal), false)
	c.wait(verify["reference"], "Succeeded")
	history := c.call("list_requests", M{"stack": target}, false)
	if len(history["items"].([]any)) != 2 {
		t.Fatal("unexpected operation count")
	}
	if after := get(); after["uid"] != before["uid"] || after["generation"] != before["generation"] {
		t.Fatal("changed target")
	}
	c.call("get_execution_logs", ev, true)
	t.Log("two individual runs and one slot increment, stable generation and stale evidence rejection passed")
	// Only this test profile may verify the unenrolled installation state
	// of local-b. It cannot request installation on that target.
	grant.Overrides = map[string][]string{"instance_id": {"local-b"}, "operation": {"verify"}}
	ops.Targets[target] = grant
	failClient := start(team, "operator", reviewer, ops)
	verifyAbsent := M{"kind": "run", "stack": target, "requestName": "event-absent", "overrides": M{"instance_id": "local-b", "operation": "verify"}}
	failed := failClient.call("request_run", failClient.confirm(key, verifyAbsent), false)
	blocked := failClient.wait(failed["reference"], "Blocked")
	if blocked["request"].(M)["reason"] != "InvalidExecutionContract" {
		t.Fatal("unexpected blocked reason")
	}
	compareCLI(t, dir, get())
	// The only administrative change in this test revokes our disposable
	// role binding. Refuse any other context, including the default config.
	contextName := os.Getenv("CONTEXT")
	if !strings.HasPrefix(contextName, "kind-iacstack-mcp-v1-") {
		t.Fatal("not our test context")
	}
	proposal["requestName"] = "event-revoked"
	consent := c.confirm(key, proposal)
	revoke := exec.CommandContext(t.Context(), "kubectl", "--kubeconfig", filepath.Join(dir, "kube"), "--context", contextName, "-n", team, "delete", "rolebinding", "events")
	if err := revoke.Run(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Second)
	c.call("request_run", consent, true)
	c.call("get_request", M{"name": "event-revoked"}, true)
	if len(c.call("list_requests", M{"stack": target}, false)["items"].([]any)) != 3 {
		t.Fatal("unexpected request after revocation")
	}
	t.Log("observed failed verification and live permission revocation before submission")
}
func compareCLI(t *testing.T, dir string, status M) {
	// Allow for cold starts of the external CLI on a shared Kind host.
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(dir, "bin/iacstack"), "kubectl", "status", "local-day2", "-n", "day2-operations", "-o", "json")
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "KUBECONFIG=" + filepath.Join(dir, "operator.kube"), "HOME=" + t.TempDir()}
	raw, e := cmd.Output()
	if e != nil {
		t.Fatal("CLI failed", e, "context", ctx.Err())
	}
	var v M
	if json.Unmarshal(raw, &v) != nil {
		t.Fatal("invalid CLI output")
	}
	for _, k := range []string{"name", "state", "reason", "condition", "conditionCurrent", "driftPending"} {
		if fmt.Sprint(v[k]) != fmt.Sprint(status[k]) {
			t.Fatal("CLI mismatch", k)
		}
	}
	if v["request"].(M)["state"] != status["request"].(M)["state"] {
		t.Fatal("slot mismatch")
	}
}
