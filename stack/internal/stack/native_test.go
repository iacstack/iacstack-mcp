package stack

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPinnedBundle(t *testing.T) {
	root := "testdata/conformance/"
	load := func(p, hash string, v any) {
		t.Helper()
		b, e := os.ReadFile(root + p)
		if e != nil || hash != "" && fmt.Sprintf("%x", sha256.Sum256(b)) != hash || json.Unmarshal(b, v) != nil {
			t.Fatal(p)
		}
	}
	var lock struct{ Controller, Manifest, Schema string }
	load("lock.json", "", &lock)
	if lock.Controller != "998e81bf152a6547951e86f1a42435c0e1dc8f71" || lock.Manifest != bundleSHA {
		t.Fatal("wrong pin")
	}
	var m struct {
		Cases []struct{ Input, Expected, InputSHA256, ExpectedSHA256, Proof, Operation string }
	}
	load("v1/manifest.json", lock.Manifest, &m)
	var schema Object
	load("v1/manifest.schema.json", lock.Schema, &schema)
	files := 0
	if err := filepath.Walk(root, func(_ string, info os.FileInfo, e error) error {
		if e == nil && !info.IsDir() {
			files++
		}
		return e
	}); err != nil || files != 3+2*len(m.Cases) {
		t.Fatal("bundle inventory")
	}
	for _, c := range m.Cases {
		var v, expected Object
		load("v1/"+c.Input, c.InputSHA256, &v)
		load("v1/"+c.Expected, c.ExpectedSHA256, &expected)
		if c.Proof != "offline" {
			continue
		}
		ok := validInputs(v, c.Operation == "overrides")
		wire, _ := json.Marshal(v)
		if ok != expected["observation"] || ok && string(wire) != expected["canonical"] {
			t.Error(c.Input)
		}
	}
}
func TestTypedIntersection(t *testing.T) {
	h := strings.Repeat("a", 64)
	p := &NativeProfile{Engine: "argo", Revision: "lab", Controller: h, CRDs: h, Runner: h, Integration: h, ReadersVerified: true, Bundle: bundleSHA}
	g := Grant{Native: p, Typed: map[string][]any{"ports": {[]any{443.0, 8443.0}}, "replicas": {0.0}, "enabled": {false, "false"}, "label": {"007"}}}
	spec := Object{"inputs": Object{"enabled": true, "replicas": int64(2), "label": "008", "ports": []any{int64(443)}}, "allowedOverrides": Object{"ports": Object{"enum": []any{[]any{int64(443), int64(8443)}}}, "enabled": Object{"enum": []any{false}}, "label": Object{"pattern": "[0-9]{3}"}, "replicas": Object{"enum": []any{int64(0)}}}}
	v := Object{"enabled": false, "replicas": 0.0, "ports": []any{443.0, 8443.0}, "label": "007"}
	if e := validateRun(spec, g, v); e != nil {
		t.Fatal(e)
	}
	v["enabled"] = "false"
	if validateRun(spec, g, v) == nil {
		t.Fatal("changed type")
	}
	v["enabled"] = false
	p.ReadersVerified = false
	if validateRun(spec, g, v) == nil {
		t.Fatal("unverified reader")
	}
}
func TestDriftCoverage(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	o := stackObject("web")
	obj(o, "spec")["reconciliation"] = Object{"driftCheckInterval": "1h"}
	d := Object{"version": "v1", "source": "Reconcile", "state": "Detected", "reason": "Confirmed", "observedGeneration": int64(2), "stackUID": uid(o), "lastObservedAt": now.Format(time.RFC3339), "continuity": true, "evidenceUID": "wf"}
	o["status"] = Object{"observedGeneration": int64(2), "execution": Object{"workflowUID": "wf", "intent": Object{"uid": uid(o)}}, "driftObservation": d}
	for _, h := range []int{23, 24, 25} {
		d["firstDetectedAt"] = now.Add(-time.Duration(h) * time.Hour).Format(time.RFC3339)
		if driftEvidence(o, now).overDay() != (h > 24) {
			t.Fatal(h)
		}
	}
	if driftEvidence(o, now.Add(time.Hour)).overDay() {
		t.Fatal("gap")
	}
	obj(o, "status")["check"] = Object{"phase": "Reserved"}
	if driftEvidence(o, now).overDay() {
		t.Fatal("pending")
	}
}
func TestVisibleDescendants(t *testing.T) {
	nodes := map[string]Object{"network": stackObject("network"), "a": stackObject("a", "network"), "b": stackObject("b", "network"), "web": stackObject("web", "a", "b")}
	s, _ := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		enc := json.NewEncoder(w)
		n := filepath.Base(r.URL.Path)
		if n == "iacstacks" {
			enc.Encode(Object{"apiVersion": contract, "kind": "IaCStackList", "items": []Object{nodes["a"], nodes["b"], nodes["web"], stackObject("private", "network")}})
			return
		}
		if o := nodes[n]; o != nil {
			enc.Encode(o)
			return
		}
		http.Error(w, "unavailable", 403)
	})
	g, e := s.graph(t.Context(), GraphInput{Target: Target{"network"}, Descendants: true})
	raw, _ := json.Marshal(g)
	if e != nil || len(g.Nodes) != 4 || len(g.Edges) != 4 || len(g.Partial) == 0 || strings.Contains(string(raw), "private") {
		t.Fatal(e, string(raw))
	}
}

func TestSignedCheckDelivery(t *testing.T) {
	h := strings.Repeat("a", 64)
	p := &NativeProfile{Engine: "tekton", Revision: "lab", Controller: h, CRDs: h, Runner: h, Integration: h, ReadersVerified: true, Bundle: bundleSHA}
	var writes atomic.Int32
	var receipt atomic.Value
	s, _ := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		enc := json.NewEncoder(w)
		switch filepath.Base(r.URL.Path) {
		case "v1alpha1":
			enc.Encode(Object{"groupVersion": contract, "resources": []Object{{"name": stacks.Resource, "kind": kinds[stacks], "namespaced": true, "verbs": []string{"get"}}, {"name": checks.Resource, "kind": kinds[checks], "namespaced": true, "verbs": []string{"get", "create"}}}})
		case "selfsubjectreviews":
			enc.Encode(Object{"kind": "SelfSubjectReview", "apiVersion": "authentication.k8s.io/v1", "status": Object{"userInfo": Object{"uid": "actor", "username": "user"}}})
		case "selfsubjectaccessreviews":
			var body Object
			_ = json.NewDecoder(r.Body).Decode(&body)
			a := obj(obj(body, "spec"), "resourceAttributes")
			enc.Encode(Object{"kind": "SelfSubjectAccessReview", "apiVersion": "authorization.k8s.io/v1", "status": Object{"allowed": a["resource"] == checks.Resource && a["verb"] == "create"}})
		case "web":
			o := stackObject("web")
			o["status"] = Object{"capabilities": Object{"version": "v1", "generation": 2, "engine": "tekton", "check": true, "alias": "linux", "integrationHash": h, "intentHash": h, "resolutionHash": h}}
			enc.Encode(o)
		case "inspect":
			if stored := receipt.Load(); stored != nil {
				enc.Encode(stored)
				return
			}
			http.NotFound(w, r)
		case checks.Resource:
			writes.Add(1)
			var body Object
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["kind"] != "IaCStackCheckRequest" || obj(body, "spec")["operation"] != "Check" || obj(body, "spec")["runtimeOverrides"] != nil {
				t.Error("unexpected operation")
			}
			meta(body)["uid"] = "check-uid"
			meta(body)["generation"] = 1
			body["status"] = Object{"eventID": h, "observedGeneration": 1, "phase": "Succeeded", "reason": "NoChanges", "closure": "Confirmed", "namespace": "team", "workflow": "job", "workflowUID": "native", "finishedAt": "2026-12-25T12:00:00Z"}
			receipt.Store(body)
			http.Error(w, "response lost", 500)
		default:
			t.Error("unexpected fixture route")
			http.NotFound(w, r)
		}
	})
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	key, _ := x509.MarshalPKIXPublicKey(pub)
	s.Operations = &Operations{Reviewer: base64.StdEncoding.EncodeToString(key), Client: "test", ClientVersion: "1", Username: "user", UserUID: "actor", Ledger: t.TempDir(), Targets: map[string]Grant{"web": {Generation: 2, UID: "id-web", Check: true, Native: p, Impact: "inspect only"}}}
	ctx := t.Context()
	ticket, e := s.prepare(ctx, Proposal{Kind: "check", Stack: "web", RequestName: "inspect"})
	if e != nil || ticket.Summary.Contract != consentV2 || !ticket.Summary.ValidContract() {
		t.Fatal(e)
	}
	proof := Confirmation{ticket.Summary.Nonce, base64.StdEncoding.EncodeToString(ed25519.Sign(priv, ticket.Summary.Bytes()))}
	got, e := s.submit("check")(ctx, proof)
	if e != nil || got.Ref.UID != "check-uid" || got.State != "ObservedAfterError" {
		t.Fatal(got, e)
	}
	if _, e = s.submit("check")(ctx, proof); e == nil || writes.Load() != 1 {
		t.Fatal("duplicate submission")
	}
	final, e := s.result(ctx, got.Ref)
	if e != nil || !final.Terminal || final.State != "Succeeded" {
		t.Fatal(final, e)
	}
}

func TestTektonAuxiliaryEvidence(t *testing.T) {
	spec := Object{"tasks": []any{Object{"name": "notify"}}}
	raw, _ := json.Marshal(spec)
	b := Object{"namespace": "team", "engine": "tekton", "apiVersion": "tekton.dev/v1", "kind": "PipelineRun", "sha256": fmt.Sprintf("%x", sha256.Sum256(raw)), "serviceAccountName": "runner"}
	stack := stackObject("web")
	stack["status"] = Object{"execution": Object{"intent": Object{"uid": uid(stack)}, "integration": b, "workflowUID": "wf", "workflow": "build", "sequence": 1}}
	parent := Object{"apiVersion": "tekton.dev/v1", "kind": "PipelineRun", "metadata": Object{"uid": "wf", "name": "build", "namespace": "team", "annotations": Object{"iacstack.io/uid": uid(stack), "iacstack.io/stack": "web", "iacstack.io/namespace": "team"}}, "spec": Object{"pipelineSpec": spec, "taskRunTemplate": Object{"serviceAccountName": "runner"}}, "status": Object{"childReferences": []any{Object{"uid": "child", "name": "notify-1", "kind": "TaskRun", "apiVersion": "tekton.dev/v1", "pipelineTaskName": "notify"}}}}
	owner := Object{"apiVersion": "tekton.dev/v1", "kind": "PipelineRun", "uid": "wf", "name": "build", "controller": true}
	var replaced, multi atomic.Bool
	s, _ := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		enc := json.NewEncoder(w)
		switch filepath.Base(r.URL.Path) {
		case "web":
			enc.Encode(stack)
		case "build":
			enc.Encode(parent)
		case "notify-1":
			id := "child"
			if replaced.Load() {
				id = "replacement"
			}
			var steps []any
			if multi.Load() {
				steps = []any{Object{"container": "step-post", "terminated": Object{"exitCode": 2}}, Object{"container": "step-prepare", "terminated": Object{"exitCode": 0}}}
			}
			enc.Encode(Object{"apiVersion": "tekton.dev/v1", "kind": "TaskRun", "metadata": Object{"uid": id, "name": "notify-1", "namespace": "team", "ownerReferences": []any{owner}, "labels": Object{"tekton.dev/pipelineTask": "notify"}}, "spec": Object{"serviceAccountName": "runner"}, "status": Object{"steps": steps, "conditions": []any{Object{"type": "Succeeded", "status": "False"}}}})
		default:
			http.NotFound(w, r)
		}
	})
	q := EvidenceInput{Target{"web"}, 1, "wf"}
	got, e := s.steps(t.Context(), q)
	if e != nil || len(got.Items) != 1 || got.Items[0].Phase != "Failed" || got.Items[0].Template != "notify" {
		t.Fatal(got, e)
	}
	multi.Store(true)
	split, e := s.steps(t.Context(), q)
	if e != nil || len(split.Items) != 2 {
		t.Fatal(split, e)
	}
	phases := map[string]string{}
	for _, step := range split.Items {
		phases[step.Template] = step.Phase
	}
	if phases["notify.step-post"] != "Failed" || phases["notify.step-prepare"] != "Succeeded" {
		t.Fatal(phases)
	}
	replaced.Store(true)
	if _, e = s.steps(t.Context(), q); e != Conflict {
		t.Fatal(e)
	}
}

func TestPaymentsDriftFleet(t *testing.T) {
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	rows := []Object{}
	for n := 0; n < 13; n++ {
		o := stackObject(fmt.Sprintf("app-%d", n))
		rows = append(rows, o)
		labels := Object{"iacstack.io/team": "payments", "iacstack.io/environment": "production"}
		meta(o)["labels"] = labels
		obj(o, "spec")["reconciliation"] = Object{"driftCheckInterval": "1h"}
		hash := strings.Repeat("a", 64)
		at := now.Format(time.RFC3339)
		d := Object{"version": "v1", "state": "Detected", "source": "Check", "reason": "Confirmed", "observedGeneration": int64(2), "stackUID": uid(o), "firstDetectedAt": now.Add(-25 * time.Hour).Format(time.RFC3339), "lastObservedAt": at, "continuity": true, "evidenceUID": "check"}
		x := Object{"workflow": "job", "workflowUID": "wf", "intentHash": hash, "sequence": int64(1), "intent": Object{"uid": uid(o)}}
		c := Object{"type": "Failed", "reason": "ExecutionFailed", "status": "True", "observedGeneration": int64(2)}
		check := Object{"uid": "check", "closure": "Confirmed", "phase": "Succeeded", "resolutionHash": hash, "finishedAt": at, "reason": "ChangesDetected", "baseWorkflowUID": "wf"}
		o["status"] = Object{"observedGeneration": int64(2), "capabilities": Object{"resolutionHash": hash}, "execution": x, "check": check, "conditions": []any{c}, "driftObservation": d}
		switch {
		case n < 3:
			c["type"], c["reason"] = "ExecutionWaiting", "Waiting"
			expires := now.Add(time.Hour).Format(time.RFC3339)
			x["phase"], x["approvalState"] = "Waiting", "Pending"
			x["approval"] = Object{"pending": true, "intentHash": hash, "workflow": "job", "workflowUID": "wf", "nodeID": "node", "planID": hash, "expiresAt": expires}
			x["reviewBinding"] = Object{"version": "v1", "state": "Current", "reason": "Bound", "stackUID": uid(o), "observedGeneration": int64(2), "sequence": int64(1), "nodeID": "node", "planID": hash, "workflowUID": "wf", "expiresAt": expires}
		case n < 5:
			c["type"], c["reason"] = "ExecutionWaiting", "WaitingForDriftRemediationWindow"
		case n == 5:
			c["type"], c["reason"] = "ReconcilePending", "DependencyBlocked"
		case n == 8:
			d["firstDetectedAt"] = now.Add(-24 * time.Hour).Format(time.RFC3339)
		case n == 9:
			d["continuity"] = false
		case n == 10:
			labels["iacstack.io/team"] = "orders"
		case n == 11:
			labels["iacstack.io/environment"] = "test"
		case n == 12:
			stale := now.Add(-2 * time.Hour).Format(time.RFC3339)
			d["firstDetectedAt"] = now.Add(-30 * time.Hour).Format(time.RFC3339)
			d["lastObservedAt"], check["finishedAt"] = stale, stale
		}
	}
	s, _ := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Error("unexpected write")
			w.WriteHeader(405)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(Object{"apiVersion": contract, "kind": "IaCStackList", "items": rows})
	})
	page, err := s.fleetAt(t.Context(), FleetQuery{Team: "payments", Environment: "production", OverDay: true}, func() time.Time { return now })
	counts := map[string]int{}
	for _, item := range page.Items {
		counts[item.RemediationBlocker]++
	}
	if err != nil || !page.Partial || len(page.Items) != 8 || counts["Approval"] != 3 || counts["Window"] != 2 || counts["Dependency"] != 1 || counts["Failure"] != 2 {
		t.Fatal(err, counts, page.Partial)
	}
}

func TestCheckReceipt(t *testing.T) {
	st := Object{"observedGeneration": int64(1), "phase": "Succeeded", "reason": "ChangesDetected", "closure": "Confirmed", "namespace": "lab", "workflow": "inspect", "workflowUID": "native", "eventID": strings.Repeat("e", 64), "finishedAt": "2026-10-25T10:00:00Z"}
	spec := Object{"operation": "Check", "stackRef": Object{"uid": "stack", "name": "web", "generation": int64(1)}}
	item := Object{"metadata": Object{"name": "inspect", "uid": "ticket", "generation": int64(1)}, "spec": spec, "status": st}
	if v, e := checkReceipt(item); e != nil || !v.Observed || v.Phase != "Succeeded" {
		t.Fatal(v, e)
	}
	for k, bad := range (Object{"eventID": "", "observedGeneration": int64(0), "closure": "Unknown", "workflowUID": ""}) {
		old := st[k]
		st[k] = bad
		if v, e := checkReceipt(item); e != nil || v.Observed || v.Phase != "Unknown" {
			t.Fatal(k, v, e)
		}
		st[k] = old
	}
	spec["operation"] = "Other"
	if _, e := checkReceipt(item); e != Conflict {
		t.Fatal(e)
	}
}
