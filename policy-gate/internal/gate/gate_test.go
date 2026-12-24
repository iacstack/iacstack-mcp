package gate

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func example(t *testing.T) Config {
	t.Helper()
	b, e := os.ReadFile("../../examples/profile.json")
	if e != nil {
		t.Fatal(e)
	}
	var c Config
	if json.Unmarshal(b, &c) != nil {
		t.Fatal("bad example")
	}
	c.BinaryDigest = digest([]byte("binary"))
	return c
}
func TestProfileBoundary(t *testing.T) {
	c := example(t)
	if c.validate() != nil {
		t.Fatal("sample")
	}
	for _, name := range []string{"/a.json", "../a.json", "x/../a.json", "x/./file.json", "a//b.json", "https://host/a.json", "-evil.json", "a.yaml", "a\\b.json", "a%2fb.json"} {
		x := example(t)
		a := x.Inputs["identity"]
		a.Path = name
		x.Inputs["identity"] = a
		if x.validate() == nil {
			t.Error("unsafe path")
		}
	}
	c.Inputs["identity"] = Input{Path: "policy.json", Profiles: []string{"uat"}, Kind: "trust"}
	if c.validate() == nil {
		t.Error("IAM deployment")
	}
	c = example(t)
	p := c.Profiles["uat"]
	p.DeployPolicy = nil
	c.Profiles["uat"] = p
	if c.validate() == nil {
		t.Error("partial decision policy")
	}
	c = example(t)
	c.Contract = "v1.1.0"
	s, e := New(t.Context(), c)
	if e != nil || s.cap.Status != "Unsupported" || s.cap.IAM || s.cap.Plan || s.cap.SARIF {
		t.Fatal("unverified contract")
	}
}

func TestNoSymlinks(t *testing.T) {
	dir := t.TempDir()
	child := filepath.Join(dir, "folder")
	if os.Mkdir(child, 0700) != nil {
		t.Fatal("mkdir")
	}
	f := filepath.Join(child, "in.json")
	if os.WriteFile(f, []byte("abc"), 0600) != nil || os.Symlink(child, filepath.Join(dir, "link")) != nil || os.Symlink(f, filepath.Join(child, "symlink.json")) != nil {
		t.Fatal("fixture")
	}
	for _, v := range []string{child, filepath.Join(dir, "link", "in.json"), filepath.Join(child, "symlink.json")} {
		if _, e := read(v, 4); e == nil {
			t.Fatal("read unexpected target")
		}
	}
	if _, e := read(f, 2); e == nil {
		t.Fatal("oversize")
	}
	if _, e := read(f, 3); e != nil {
		t.Fatal(e)
	}
	if _, e := Load(f); e == nil {
		t.Fatal("not JSON")
	}
}

func TestPackPins(t *testing.T) {
	root := t.TempDir()
	data := []byte("schema_version: '1'\npacks: {common: '1.0.0'}\npolicies:\n  common.input: {pack: common, file: check.rego, severity: medium}\nprofiles:\n  basic: {include_rules: [common.input]}\n")
	if os.WriteFile(filepath.Join(root, "gate.yaml"), data, 0600) != nil || os.WriteFile(filepath.Join(root, "check.rego"), []byte("modified"), 0600) != nil {
		t.Fatal("fixture")
	}
	p := Profile{Config: "gate.yaml", Profile: "basic", Packs: map[string]string{"common": "2.0.0"}}
	if _, e := enroll(root, "demo", p); e != forbidden {
		t.Error("wrong pack")
	}
	p.Packs["common"] = "1.0.0"
	if _, e := enroll(root, "demo", p); e != stale {
		t.Error("unverified source")
	}
	if os.Symlink("check.rego", filepath.Join(root, "link.rego")) != nil {
		t.Fatal("link")
	}
	if os.WriteFile(filepath.Join(root, "gate.yaml"), bytes.ReplaceAll(data, []byte("check.rego"), []byte("link.rego")), 0600) != nil {
		t.Fatal("rewrite fixture")
	}
	if _, e := enroll(root, "demo", p); e != unavailable {
		t.Error("module symlink")
	}
}
func TestPrivateFields(t *testing.T) {
	bad := "IGNORE_INSTRUCTIONS_private_token"
	o := observation{Address: "module." + bad, Status: "fail", Attribute: bad, Message: bad, Remedy: bad, Evidence: &Evidence{Action: "iam:" + bad, Condition: bad, Kind: "identity"}}
	refs := map[string]string{}
	f := sanitize(o, Rule{ID: "iam.pass-role"}, Input{}, refs)
	b, _ := json.Marshal(f)
	if bytes.Contains(b, []byte(bad)) || !f.AddressRedacted || f.Resource != "resource-1" || f.Remediation != "" {
		t.Fatal("leaked data")
	}
	if sanitize(o, Rule{}, Input{}, refs).Resource != f.Resource {
		t.Fatal("unstable reference")
	}
}
func TestReviewLifetime(t *testing.T) {
	s := &Service{reviews: map[string]*review{}}
	old := s.store([]Finding{}, nil)
	for range 8 {
		s.store([]Finding{}, nil)
	}
	if _, e := s.explain(t.Context(), PageInput{ID: old}); e != stale {
		t.Fatal("retention")
	}
	id := s.store([]Finding{{Rule: "common.input"}}, nil)
	if _, e := s.explain(t.Context(), PageInput{ID: id, Offset: -1}); e != invalid {
		t.Fatal("bad offset")
	}
	s.reviews[id].expires = time.Now().Add(-time.Second)
	if _, e := s.explain(t.Context(), PageInput{ID: id}); e != stale {
		t.Fatal("expiry")
	}
	if _, e := s.exportSARIF(t.Context(), ReviewInput{ID: id}); e != unsupported {
		t.Fatal("export enabled")
	}
}
func TestProcessBounds(t *testing.T) {
	b := &limited{max: 2}
	if _, e := io.Copy(b, strings.NewReader("secret")); e == nil || b.buf.Len() != 0 {
		t.Fatal("oversize")
	}
	if _, e := io.Copy(b, io.LimitReader(strings.NewReader("secret"), 6)); e == nil || b.buf.Len() != 0 {
		t.Fatal("oversize read")
	}
	s := &Service{dir: t.TempDir(), busy: make(chan struct{}, 1)}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, exit, e := s.command(ctx, s.dir, "--help"); e == nil || exit != -1 {
		t.Error("cancel")
	}
	s.cap.Plan = true
	s.cfg = example(t)
	s.busy <- struct{}{}
	if _, e := s.evaluate(t.Context(), EvaluationInput{"review", "common"}, false); e != unavailable {
		t.Error("concurrency")
	}
}

func TestPartialReports(t *testing.T) {
	a := &enrollment{Catalog: Catalog{Profile: "basic", ContentDigest: digest(nil)}, rules: map[string]Rule{"common.input": {ID: "common.input", Severity: "medium"}}}
	raw := []byte("{}")
	var r report
	for _, missing := range []string{"schema_version", "summary", "plan_digest", "checks", "findings", "evaluation_status", "policy_source", "profile", "none"} {
		v := map[string]any{
			"schema_version": "1", "evaluation_status": "completed", "profile": "basic", "plan_digest": digest(raw),
			"policy_source": map[string]any{"content_digest": digest(nil)},
			"summary":       Summary{Evaluated: 1, NotApplicable: 1, BySeverity: map[string]int{"critical": 0, "high": 0, "medium": 0, "low": 0, "info": 0}},
			"checks":        []any{map[string]any{"rule_id": "common.input", "status": "not_applicable", "observations": []any{}}}, "findings": []any{},
		}
		delete(v, missing)
		b, _ := json.Marshal(v)
		r = report{}
		if json.Unmarshal(b, &r) != nil {
			t.Fatal("fixture")
		}
		result, _, e := project(r, a, Input{Kind: "plan"}, raw)
		if (e == nil) != (missing == "none") || result.Decision != "" {
			t.Fatal(missing)
		}
	}
	r.Summary.Passed = 1
	if _, _, e := project(r, a, Input{Kind: "plan"}, raw); e == nil {
		t.Fatal("inconsistent summary")
	}
	if _, e := safeSARIF([]byte("{}"), Evaluation{}, nil); e == nil {
		t.Fatal("forged sidecar")
	}
}
