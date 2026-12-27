package e2e

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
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

const candidate = "af0d649836f501a9d2e931a20eec309da84dc689"

func TestRetryKind(t *testing.T) {
	dir := os.Getenv("STACK_MCP_RETRY_KIND")
	if dir == "" {
		t.Skip("only the pinned controller Kind lab")
	}
	read := func(file string) string {
		b, e := os.ReadFile(filepath.Join(dir, file))
		if e != nil {
			t.Fatal(e)
		}
		return strings.TrimSpace(string(b))
	}
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	pin, mode := candidate, "Development"
	if os.Getenv("STACK_MCP_085") == dir {
		pin, mode = "3234ab12ce710f58af09a306e59cb2697152bfac", "Enabled"
	}
	der, _ := x509.MarshalPKIXPublicKey(pub)
	connect := func(t *testing.T, actor, stackName, revision string) client {
		actorFile := "uid"
		if actor == "mismatch" {
			actor, actorFile = "operator", "reader-uid"
		}
		if actor == "reader" {
			actorFile = "reader-uid"
		}
		cfg := stack.Config{Cluster: "kind-lab", Context: "lab", Namespace: "retry-lab", RetryContract: revision,
			Operations: &stack.Operations{Ledger: t.TempDir(), Client: "stack-console", ClientVersion: "1", Reviewer: base64.StdEncoding.EncodeToString(der),
				Username: "system:serviceaccount:day2-operations:" + actor, UserUID: read(actorFile),
				Targets: map[string]stack.Grant{stackName: {Retry: true, Generation: 1, UID: read(stackName + "-uid"), Revision: "probe-v1", Impact: "Retry the local pre-claim failure without changing inputs"}}}}
		if revision == pin && mode == "Enabled" {
			cfg.ControllerVersion = "v0.8.5"
		}
		file := filepath.Join(t.TempDir(), "profile")
		b, _ := json.Marshal(cfg)
		if e := os.WriteFile(file, b, 0600); e != nil {
			t.Fatal(e)
		}
		cmd := exec.Command(filepath.Join(dir, "bin/iacstack-mcp"), "-config", file, "-kubeconfig", filepath.Join(dir, actor+".kube"))
		cmd.Env = []string{"LANG=C"}
		s, e := mcp.NewClient(&mcp.Implementation{Name: "stack-console", Version: "1"}, nil).Connect(t.Context(), &mcp.CommandTransport{Command: cmd}, &mcp.ClientSessionOptions{ProtocolVersion: "2025-11-25"})
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { s.Close() })
		return client{t, s}
	}
	for _, n := range []string{"continuous", "individual"} {
		t.Run(n, func(t *testing.T) {
			c := connect(t, "operator", n, pin)
			if !slices.Contains(c.tools(), "request_retry") || slices.Contains(c.tools(), "request_run") || c.call("capabilities", M{}, false)["manualRetry"] != mode {
				t.Fatal("retry discovery")
			}
			old := connect(t, "operator", n, "")
			if slices.Contains(old.tools(), "request_retry") || old.call("capabilities", M{}, false)["manualRetry"] != "Unsupported" {
				t.Fatal("default profile authorized retry")
			}
			get := func() M { return c.call("get_stack_status", M{"name": n}, false)["execution"].(M) }
			prev := get()
			if prev["retryEligible"] != true || prev["phase"] != "Failed" || prev["closure"] != "Confirmed" {
				t.Fatal("not eligible", prev["phase"], prev["retryBlockedReason"])
			}
			original := ""
			if n == "individual" {
				run := c.call("get_request", M{"name": "original"}, false)
				if run["phase"] != "Failed" {
					t.Fatal("original must be failed")
				}
				original = run["uid"].(string)
			}
			uid := prev["workflow"].(M)["uid"]
			p := M{"kind": "retry", "stack": n, "executionUID": uid}
			old.call("prepare_operation", p, true)
			reader := connect(t, "reader", n, pin)
			if slices.Contains(reader.tools(), "request_retry") || reader.call("capabilities", M{}, false)["manualRetry"] != "ReadOnly" {
				t.Fatal("retry granted to a read-only actor")
			}
			reader.call("prepare_operation", p, true)
			mismatch := connect(t, "mismatch", n, pin)
			if slices.Contains(mismatch.tools(), "request_retry") {
				t.Fatal("trusted a mismatched principal UID")
			}
			mismatch.call("prepare_operation", p, true)
			c.call("prepare_operation", M{"kind": "retry", "stack": n, "executionUID": "stale"}, true)
			c.call("prepare_operation", M{"kind": "retry", "stack": n, "executionUID": uid, "overrides": M{"id": "changed"}}, true)
			c.call("prepare_operation", M{"kind": "retry", "stack": n, "executionUID": uid, "requestName": "replacement"}, true)
			sign := func(h client) stack.Confirmation {
				resp := h.call("prepare_operation", p, false)
				wire, e := base64.RawURLEncoding.DecodeString(resp["ticket"].(string))
				var review stack.Review
				if e != nil || json.Unmarshal(wire, &review) != nil || review.Retry == nil || review.Target.UID != read(n+"-uid") || review.Retry.WorkflowUID != uid || review.Retry.Sequence != 1 || review.Retry.Attempt != 0 || review.Retry.RunRequestUID != original || review.Retry.SnapshotHash == "" || strings.Contains(string(wire), "frozen") {
					t.Fatal("unexpected confirmation scope")
				}
				return stack.Confirmation{Nonce: review.Nonce, Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(key, wire))}
			}
			if n == "continuous" {
				// The isolated lab administrator can change this test binding.
				// No admin credentials are shared with either MCP process.
				contextName := os.Getenv("CONTEXT")
				if !strings.HasPrefix(contextName, "kind-iacstack-mcp-v1-") {
					t.Fatal("unexpected cluster")
				}
				admin := func(args ...string) {
					base := []string{"--kubeconfig", filepath.Join(dir, "kube"), "--context", contextName, "-n", "retry-lab"}
					if err := exec.CommandContext(t.Context(), "kubectl", append(base, args...)...).Run(); err != nil {
						t.Fatal("fixture binding", err)
					}
					time.Sleep(2 * time.Second)
				}
				admin("create", "rolebinding", "transient-retry", "--role=retry", "--serviceaccount=day2-operations:reader")
				transient := connect(t, "reader", n, pin)
				if !slices.Contains(transient.tools(), "request_retry") {
					t.Fatal("temporary grant not observed")
				}
				ticket := sign(transient)
				admin("delete", "rolebinding", "transient-retry")
				out, err := transient.CallTool(t.Context(), &mcp.CallToolParams{Name: "request_retry", Arguments: ticket})
				if err != nil || !out.IsError || !strings.Contains(out.Content[0].(*mcp.TextContent).Text, "Forbidden") {
					t.Fatal("live retry revocation not enforced")
				}
				c.call("get_request", M{"kind": "retry", "name": "retry-" + prev["workflow"].(M)["name"].(string)}, true)
				if after := get(); after["retryEligible"] != true || after["workflow"].(M)["uid"] != uid {
					t.Fatal("failure changed after revocation")
				}
				t.Log("retry create revoked after signing, Forbidden and original eligible failure preserved")
			}
			a := sign(c)
			second := connect(t, "operator", n, pin)
			b := sign(second)
			c.call("request_retry", M{"nonce": a.Nonce, "signature": "forged"}, true)
			second.call("request_retry", a, true)
			type delivery struct {
				out *mcp.CallToolResult
				err error
			}
			ch := make(chan delivery, 2)
			send := func(h client, q stack.Confirmation) {
				out, e := h.CallTool(t.Context(), &mcp.CallToolParams{Name: "request_retry", Arguments: q})
				ch <- delivery{out, e}
			}
			go send(c, a)
			go send(second, b)
			var ref M
			for range 2 {
				r := <-ch
				if r.err != nil {
					t.Fatal(r.err)
				}
				if r.out.IsError {
					msg := r.out.Content[0].(*mcp.TextContent).Text
					if !strings.Contains(msg, "Conflict") && !strings.Contains(msg, "Unsupported") {
						t.Fatal("submit", msg)
					}
					continue
				}
				raw, _ := json.Marshal(r.out.StructuredContent)
				var v struct {
					Data M `json:"data"`
				}
				json.Unmarshal(raw, &v)
				next := v.Data["reference"].(M)
				if ref != nil && ref["uid"] != next["uid"] {
					t.Fatal("duplicate event")
				}
				ref = next
			}
			if ref == nil || ref["name"] != "retry-"+prev["workflow"].(M)["name"].(string) {
				t.Fatal("no deterministic receipt")
			}
			c.call("request_retry", a, true)
			c.call("get_operation_result", M{"kind": "retry", "name": ref["name"], "uid": "replaced"}, true)
			got := c.wait(ref, "Succeeded")["request"].(M)
			if got["closure"] != "Confirmed" || got["attempt"] != float64(1) || got["sequence"] != float64(2) || got["workflow"].(M)["uid"] == uid || got["previousExecution"].(M)["workflowUID"] != uid {
				t.Fatal("attempt binding")
			}
			if reader.call("get_request", M{"kind": "retry", "name": ref["name"]}, false)["uid"] != ref["uid"] {
				t.Fatal("receipt UID mismatch")
			}
			now := get()
			if now["trigger"] != "ManualRetry" || now["sequence"] != float64(2) || now["retryEligible"] != false || now["retryBlockedReason"] != "NotTechnicalFailure" {
				t.Fatal("post retry", now["trigger"], now["retryBlockedReason"])
			}
			c.call("prepare_operation", M{"kind": "retry", "stack": n, "executionUID": now["workflow"].(M)["uid"]}, true)
			if n == "individual" {
				run := c.call("get_request", M{"name": "original"}, false)
				if run["uid"] != original || run["phase"] != "Failed" || now["runUID"] != original {
					t.Fatal("original RunRequest changed")
				}
			}
			t.Log("reader and wrong principal UID denied, competing test signatures, one retry identity, attempt 0 -> 1, sequence 1 -> 2, closure Confirmed")
		})
	}
}
