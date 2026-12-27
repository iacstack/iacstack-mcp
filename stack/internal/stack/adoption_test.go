package stack

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGuidesAndFeedback(t *testing.T) {
	for _, lang := range []string{"en", "pt-BR"} {
		out, e := guides(t.Context(), GuideQuery{Language: lang})
		if e != nil || len(out["guides"].([]Guide)) != 10 {
			t.Fatal(e)
		}
		for _, v := range out["guides"].([]Guide) {
			if len(v.References) == 0 {
				t.Fatal(v.Topic)
			}
			for _, ref := range v.References {
				if !strings.Contains(ref, revision085) && !strings.Contains(ref, "d8c078cfd83dd5e6d35604be509dafc301bff228") && !strings.Contains(ref, "e7b043f9cbbd92a2d88d1b25901447b2cc907b78") && !strings.Contains(ref, "8f089017af714b4181af9b10e01b05e517fa3ba3") {
					t.Fatal("unpinned")
				}
			}
		}
	}
	if _, e := guides(t.Context(), GuideQuery{Topic: "backlog"}); e != Invalid {
		t.Fatal(e)
	}
	if _, e := feedback(t.Context(), Feedback{Action: "submit"}); e != Invalid {
		t.Fatal(e)
	}
	for _, cat := range []string{"environment", "configuration", "documentation", "limitation", "possible-bug"} {
		out, e := feedback(t.Context(), Feedback{Action: "draft", Category: cat, Scenario: "closure"})
		if e != nil || out["sent"] != false || out["reviewRequired"] != true || !strings.Contains(str(out, "markdown"), "Observed") {
			t.Fatal(cat)
		}
	}
	if _, e := feedback(t.Context(), Feedback{Action: "draft", Category: "documentation", Scenario: "private-server"}); e != Invalid {
		t.Fatal(e)
	}
}
func TestPublicIntentSubset(t *testing.T) {
	good := IntentDraft{Name: "app", Workflow: "managed", Repository: "catalog", Version: "v1", Path: "apps/demo", Mode: "Continuous", Depends: []DependencyDraft{{"net", true}}, Refs: map[string]RefDraft{"network": {"net", "net-id"}}, Inputs: Object{"ports": []any{float64(0), true, "007"}}, Outputs: []string{"public-id"}, Metadata: []string{"BUILD_ID"}}
	d, e := draft(t.Context(), good)
	if e != nil || digest(obj(d, "manifest")) != d["sha256"] {
		t.Fatal(e)
	}
	for _, change := range []func(*IntentDraft){
		func(q *IntentDraft) { q.Path = "../private" },
		func(q *IntentDraft) { q.Path = "a//b" },
		func(q *IntentDraft) { q.Depends = []DependencyDraft{{"app", false}} },
		func(q *IntentDraft) { q.Depends = nil },
		func(q *IntentDraft) { q.Inputs = Object{"network": true} },
		func(q *IntentDraft) { q.Inputs = Object{"obj": Object{"private_key": "x"}} },
		func(q *IntentDraft) { q.Inputs = Object{"arg": "$(id)"} },
		func(q *IntentDraft) { q.Inputs = Object{"tag": nil} },
		func(q *IntentDraft) { q.Mode = "Apply" },
		func(q *IntentDraft) { q.Outputs = []string{"a", "a"} },
		func(q *IntentDraft) { q.Metadata = []string{"ACCESS_KEY_ID"} },
		func(q *IntentDraft) { q.Metadata = []string{"not-env"} },
	} {
		q := good
		change(&q)
		if _, e := draft(t.Context(), q); e != Invalid {
			t.Fatal("invalid draft accepted")
		}
	}
}
func TestRecipeImagePins(t *testing.T) {
	ref := "registry.example.org/ops/runner@sha256:"
	for _, bad := range []string{"demo:latest", "repository@sha256:" + strings.Repeat("e", 64), ref + strings.Repeat("0", 64), ref + "f4659b9658e9df58b333130a25ef4a8676ebf6aa68c7784d295dec7c3d95c031", ref + "90d17b2ce70cd140f586cb0f027222ce244bd461b32218bb3782c6d72994fcc6"} {
		if (RunnerPins{OpenTofu: bad}).valid() {
			t.Fatal("unusable runner accepted")
		}
	}
	if (RunnerPins{Gate: true}).valid() || !(RunnerPins{OpenTofu: ref + strings.Repeat("b", 64)}).valid() {
		t.Fatal("runner profile")
	}
}

func TestOfflineBoundary(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "example.yaml")
	if os.WriteFile(file, []byte("public"), 0600) != nil {
		t.Fatal("write")
	}
	if _, e := snapshot(file, 6); e != nil {
		t.Fatal(e)
	}
	link := filepath.Join(dir, "parent")
	if os.Symlink(dir, link) != nil {
		t.Fatal("link")
	}
	for _, p := range []string{dir, filepath.Join(link, "example.yaml"), dir + "/../" + filepath.Base(dir) + "/example.yaml", "relative"} {
		if _, e := snapshot(p, 64); e != Invalid {
			t.Fatal("unsafe source")
		}
	}
	if _, e := snapshot(file, 5); e != Invalid {
		t.Fatal(e)
	}
	if _, e := Offline(file, "", RunnerPins{}); e != Invalid {
		t.Fatal(e)
	}
	if _, e := Offline("", file, RunnerPins{}); e != Invalid {
		t.Fatal(e)
	}
	if _, e := Offline("", "", RunnerPins{}); e != nil {
		t.Fatal(e)
	}
	for _, q := range []WorkflowDraft{{Engine: "argo", Name: "--help", Tool: "terraform"}, {Engine: "tekton", Name: "demo", Tool: "arbitrary"}, {Engine: "argo", Name: "demo", Tool: "opentofu", Preset: "../x"}} {
		if _, e := (author{}).generate(t.Context(), q); e != Invalid {
			t.Fatal(e)
		}
	}
}
func TestReleaseBoundaries(t *testing.T) {
	c := Config{ControllerVersion: release085, RetryContract: revision085, PublicData: map[string]PublicGrant{"demo": {UID: "someuid", Outputs: map[string][]any{"tier": {"small"}}}}}
	s := Service{Config: c}
	if !s.retryPinned() || !s.validRelease() || !s.requiresClosure() || s.finished("") || s.finished("Unknown") || s.finished("Active") || !s.finished("Confirmed") {
		t.Fatal("release")
	}
	for _, pin := range []string{"", "v0.8.4", "latest"} {
		s.ControllerVersion = pin
		if s.validRelease() || s.retryPinned() {
			t.Fatal(pin)
		}
	}
	c.PublicData["demo"].Outputs["credential"] = []any{"x"}
	if c.validRelease() {
		t.Fatal("protected output")
	}
}

func TestCheckEventIdentity(t *testing.T) {
	s := Service{Config: Config{Namespace: "lab", ControllerVersion: release085}}
	spec := Object{"stackRef": Object{"name": "web", "uid": "stack", "generation": int64(1)}, "operation": "Check"}
	wire, _ := json.Marshal([]any{"lab", "receipt", spec})
	status := Object{"phase": "Running", "eventID": checksum(wire), "observedGeneration": int64(1)}
	o := Object{"metadata": Object{"name": "receipt", "generation": int64(1)}, "spec": spec, "status": status}
	if r, e := s.projectCheck(o); e != nil || !r.Observed {
		t.Fatal(e)
	}
	meta(o)["name"] = "replacement"
	if _, e := s.projectCheck(o); e != Conflict {
		t.Fatal("event mismatch")
	}
}
func TestPublicationProvenance(t *testing.T) {
	stamp := "2026-12-27T00:00:00Z"
	h := strings.Repeat("a", 64)
	data := Object{"tier": "small", "extra": "unlisted"}
	x := Object{"closure": "Confirmed", "result": "Ready", "phase": "Succeeded", "finishedAt": stamp, "sequence": int64(2), "workflowUID": "wf", "intentHash": h, "definitionDigest": h, "intent": Object{"uid": "uid", "generation": int64(1), "revisionAnnotation": "rev"}}
	pub := Object{"state": "Fresh", "version": "v1", "intentHash": h, "definitionDigest": h, "workflowUID": "wf", "uid": "uid", "generation": int64(1), "sequence": int64(2), "revision": "rev", "observedAt": stamp, "sha256": digest(data)}
	st := Object{"execution": x, "outputPublication": pub, "outputs": data, "observedGeneration": int64(1), "conditions": []any{Object{"type": "Ready", "status": "True", "observedGeneration": int64(1)}}}
	o := Object{"metadata": Object{"name": "demo", "uid": "uid", "generation": int64(1), "annotations": Object{"iacstack.io/revision": "rev"}}, "spec": Object{"outputs": []any{"tier", "extra"}}, "status": st}
	get := func() Publication {
		return publication(o, "outputs", "outputPublication", "Fresh", map[string][]any{"tier": {"small"}})
	}
	b, _ := json.Marshal(get())
	if !strings.Contains(string(b), "small") || strings.Contains(string(b), "unlisted") {
		t.Fatal("projection")
	}
	for _, item := range []struct {
		m   Object
		bad Object
	}{
		{pub, Object{"uid": "other", "state": "Stale", "sequence": int64(4), "generation": int64(3), "revision": "old", "workflowUID": "other", "sha256": "x", "observedAt": "", "intentHash": "x", "definitionDigest": "x"}},
		{x, Object{"closure": "Unknown", "observationEndedAt": stamp, "result": "Failed", "finishedAt": "", "phase": "Running"}},
		{st, Object{"observedGeneration": int64(2)}},
		{obj(o, "spec"), Object{"suspend": true, "outputs": []any{"extra"}}},
	} {
		for k, v := range item.bad {
			old := item.m[k]
			item.m[k] = v
			if get().Values != nil {
				t.Fatal(k)
			}
			item.m[k] = old
		}
	}
	data["tier"] = "large"
	pub["sha256"] = digest(data)
	if get().Values != nil {
		t.Fatal("unauthorized public value")
	}
}
