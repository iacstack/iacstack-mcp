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

	"github.com/iacstack/iacstack-mcp/stack/internal/stack"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestRelease085(t *testing.T) {
	dir := os.Getenv("STACK_MCP_085")
	if dir == "" {
		t.Skip("only the release085 Kind lane")
	}
	read := func(k string) string {
		b, e := os.ReadFile(filepath.Join(dir, k))
		if e != nil {
			t.Fatal(e)
		}
		return strings.TrimSpace(string(b))
	}
	start := func(t *testing.T, cfg stack.Config) client {
		cfg.Cluster = "kind-lab"
		cfg.ControllerVersion = "v0.8.5"
		cfg.Context = "lab"
		raw, _ := json.Marshal(cfg)
		file := filepath.Join(t.TempDir(), "profile")
		if e := os.WriteFile(file, raw, 0600); e != nil {
			t.Fatal(e)
		}
		cmd := exec.Command(filepath.Join(dir, "bin/iacstack-mcp"), "-config", file, "-kubeconfig", filepath.Join(dir, "operator.kube"))
		cmd.Env = []string{"LANG=C"}
		s, e := mcp.NewClient(&mcp.Implementation{Name: "stack-console", Version: "1"}, nil).Connect(t.Context(), &mcp.CommandTransport{Command: cmd}, &mcp.ClientSessionOptions{ProtocolVersion: "2025-11-25"})
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { s.Close() })
		return client{t, s}
	}
	for _, engine := range []string{"argo", "tekton"} {
		t.Run(engine, func(t *testing.T) {
			cfg := stack.Config{Namespace: "platform-system", WorkflowNamespace: "argo-workflows", Logs: true}
			if engine == "tekton" {
				cfg.Namespace = "tekton-lab"
				cfg.WorkflowNamespace = cfg.Namespace
			}
			c := start(t, cfg)
			if slices.Contains(c.tools(), "get_public_data") || slices.Contains(c.tools(), "request_check") {
				t.Fatal("unconfigured access")
			}
			st := c.call("get_stack_status", M{"name": "fail-plan"}, false)
			x := st["execution"].(M)
			if x["engine"] != engine || x["closure"] != "Confirmed" || x["phase"] != "Failed" || st["observedCapabilities"].(M)["engine"] != engine {
				t.Fatal("missing confirmed native failure or incorrect engine")
			}
			q := M{"name": "fail-plan", "sequence": x["sequence"], "workflowUID": x["workflow"].(M)["uid"]}
			steps := c.call("get_execution_steps", q, false)
			if len(steps["items"].([]any)) == 0 {
				t.Fatal("missing native steps")
			}
			q["node"] = steps["items"].([]any)[0].(M)["id"]
			lines := c.call("get_execution_logs", q, false)["sanitizedTail"].([]any)
			if len(lines) == 0 || lines[0] != "[redacted]" {
				t.Fatal("unsanitized native logs")
			}
			delete(q, "node")
			if c.call("get_policy_summary", q, false)["decision"] != "Unknown" {
				t.Fatal("policy inferred")
			}
			q["workflowUID"] = "unrelated"
			c.call("get_execution_steps", q, true)
		})
	}
	t.Run("public-and-check", func(t *testing.T) {
		pub, key, _ := ed25519.GenerateKey(rand.Reader)
		der, _ := x509.MarshalPKIXPublicKey(pub)
		target := "public-test"
		uid := read("public-uid")
		profile := &stack.NativeProfile{Revision: "3234ab12ce710f58af09a306e59cb2697152bfac", Bundle: "4c62eccfcdbca44203a382d88a0aa4dbacabc3c3e5b5434443d802139d753c8c", Controller: "727441c925c7c8a6c0b2adb2643c34f81769977e02cadc29d316f88b561f92e5", CRDs: "4e3662d9d5b7949869375ac4f1a28b97d31cdca8288e83b5346d3de891e8c2cf", Runner: read("check-runner"), Integration: read("public-integration"), Engine: "argo", ReadersVerified: true}
		cfg := stack.Config{Namespace: "platform-system", WorkflowNamespace: "argo-workflows", PublicData: map[string]stack.PublicGrant{target: {UID: uid, Outputs: map[string][]any{"tier": {"small"}}, ExecutionData: map[string][]any{"LAB_TOOL": {"tofu"}}}},
			Operations: &stack.Operations{Ledger: t.TempDir(), Client: "stack-console", ClientVersion: "1", Reviewer: base64.StdEncoding.EncodeToString(der), Username: "system:serviceaccount:day2-operations:operator", UserUID: read("uid"), Targets: map[string]stack.Grant{target: {Check: true, Native: profile, Generation: 1, UID: uid, Impact: "Check a synthetic target with isolated runner"}}}}
		c := start(t, cfg)
		c.call("get_public_data", M{"name": "fail-plan"}, true)
		data := c.call("get_public_data", M{"name": target}, false)
		raw, _ := json.Marshal(data)
		if strings.Contains(string(raw), "unlisted") || strings.Contains(string(raw), "hidden") || data["outputs"].(M)["state"] != "Fresh" || data["executionData"].(M)["state"] != "Collected" {
			t.Fatal("public data gate")
		}
		if data["outputs"].(M)["values"].(M)["tier"] != "small" || data["executionData"].(M)["values"].(M)["LAB_TOOL"] != "tofu" {
			t.Fatal("public data values")
		}
		t.Log("UID-bound current output and execution metadata; extra output withheld")
		if !slices.Contains(c.tools(), "request_check") || slices.Contains(c.tools(), "request_run") {
			t.Fatal("permission scope")
		}
		c.call("prepare_operation", M{"kind": "check", "stack": target, "requestName": "bad", "overrides": M{"tier": "large"}}, true)
		q := M{"kind": "check", "stack": target, "requestName": "probe-readonly"}
		resp := c.call("prepare_operation", q, false)
		wire, e := base64.RawURLEncoding.DecodeString(resp["ticket"].(string))
		var r stack.Review
		if e != nil || json.Unmarshal(wire, &r) != nil || !r.ValidContract() || r.Target.UID != uid || r.Check["integrationHash"] != profile.Integration || r.Proposal.RequestName != "probe-readonly" || r.Check["alias"] != "lab-public" {
			t.Fatal("unbound review")
		}
		confirmation := stack.Confirmation{Nonce: r.Nonce, Signature: base64.StdEncoding.EncodeToString(ed25519.Sign(key, wire))}
		delivery := c.call("request_check", confirmation, false)
		c.call("request_check", confirmation, true)
		receipt := c.wait(delivery["reference"], "Succeeded")["request"].(M)
		if receipt["closure"] != "Confirmed" || receipt["reason"] != "NoChanges" {
			t.Fatal("unexpected closure")
		}
		if len(c.call("list_requests", M{"kind": "check", "stack": target}, false)["items"].([]any)) != 1 {
			t.Fatal("retained checks")
		}
	})
}
