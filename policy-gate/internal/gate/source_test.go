package gate

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func sourceFixture(t *testing.T, plan []byte) (string, SourceEnrollment, sourceManifest) {
	t.Helper()
	root := t.TempDir()
	src := []byte("resource \"example\" \"local\" {\n  # PRIVATE_SOURCE_CANARY\n  name = \"example\"\n}\n")
	if os.Mkdir(filepath.Join(root, "nested"), 0700) != nil || os.WriteFile(filepath.Join(root, "nested/main.tf"), src, 0600) != nil {
		t.Fatal("fixture")
	}
	pin := Pin{Path: "nested/main.tf", Digest: digest(src)}
	m := sourceManifest{Schema: "1", Plan: digest(plan), Locations: []sourceEntry{
		{Address: `module.foo["one"].example.local[0]`, Attribute: "name", URI: pin.Path, SourceDigest: pin.Digest, Line: 3},
		{Address: `module.foo["two"].example.local[0]`, URI: pin.Path, SourceDigest: pin.Digest, Line: 1},
	}}
	b, _ := json.Marshal(m)
	if os.WriteFile(filepath.Join(root, "map.json"), b, 0600) != nil {
		t.Fatal("source map")
	}
	return root, SourceEnrollment{Manifest: Pin{Path: "map.json", Digest: digest(b)}, Files: []Pin{pin}}, m
}

func TestSourceSnapshotAndProjection(t *testing.T) {
	plan := []byte("{}")
	root, enrollment, m := sourceFixture(t, plan)
	ss, e := prepareSource(root, enrollment, plan)
	if e != nil {
		t.Fatal(e)
	}
	x := m.Locations[0]
	loc := &location{x.URI, x.Line}
	provenance := &SourceProvenance{Status: "mapped", Kind: "operator_supplied_attribute", Reason: "exact_metadata"}
	if !ss.accept(x.Address, x.Attribute, "mapped", loc, provenance) {
		t.Fatal("valid operator location lost")
	}
	wrong := *loc
	wrong.Line++
	for _, tc := range []struct {
		address, attr, mapping string
		loc                    *location
		provenance             *SourceProvenance
	}{
		{x.Address, x.Attribute, "mapped", &wrong, provenance},
		{x.Address, "tags", "mapped", loc, provenance},
		{`module.foo["other"].example.local[0]`, x.Attribute, "mapped", loc, provenance},
		{x.Address, x.Attribute, "mapped", &location{"/tmp/secret.tf", 3}, provenance},
		{x.Address, x.Attribute, "mapped", loc, &SourceProvenance{Status: "mapped", Kind: "forged", Reason: "exact_metadata"}},
		{x.Address, x.Attribute, "unmapped", nil, &SourceProvenance{Status: "unknown", Reason: "missing_metadata"}},
	} {
		if ss.accept(tc.address, tc.attr, tc.mapping, tc.loc, tc.provenance) {
			t.Fatal("incompatible source mapping accepted")
		}
	}
	y := m.Locations[1]
	if !ss.accept(y.Address, "name", "unmapped", nil, &SourceProvenance{Status: "partial", Reason: "resource_only"}) ||
		!ss.accept("unknown", "name", "unmapped", nil, &SourceProvenance{Status: "unknown", Reason: "missing_metadata"}) ||
		!ss.accept(y.Address, "", "mapped", &location{URI: y.URI, Line: y.Line}, &SourceProvenance{Status: "mapped", Kind: "operator_supplied_resource", Reason: "exact_metadata"}) {
		t.Fatal("unmapped/resource-only handling")
	}
	// Stage exact verified bytes even if original source changes after snapshot.
	if os.WriteFile(filepath.Join(root, x.URI), []byte("changed"), 0600) != nil {
		t.Fatal("write fixture")
	}
	dir := t.TempDir()
	if e := ss.stage(dir); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(filepath.Join(dir, "source", x.URI))
	if e != nil || digest(b) != x.SourceDigest {
		t.Fatal("snapshot reopened mutable source")
	}
	if _, e := prepareSource(root, enrollment, plan); e != stale {
		t.Fatal("modified source accepted")
	}
}

func TestSourceEnrollmentGuards(t *testing.T) {
	for _, which := range []string{"plan", "manifest", "unlisted", "traversal", "duplicate", "symlink", "line"} {
		t.Run(which, func(t *testing.T) {
			plan := []byte("{}")
			root, enrollment, m := sourceFixture(t, plan)
			switch which {
			case "plan":
				plan = []byte("new plan")
			case "manifest":
				enrollment.Manifest.Digest = digest([]byte("wrong"))
			case "unlisted":
				enrollment.Files = []Pin{{Path: "other.tf", Digest: m.Locations[0].SourceDigest}}
			case "traversal":
				m.Locations[0].URI = "../outside.tf"
			case "duplicate":
				m.Locations = append(m.Locations, m.Locations[0])
			case "symlink":
				target := filepath.Join(root, m.Locations[0].URI)
				if os.Rename(target, target+".real") != nil || os.Symlink("main.tf.real", target) != nil {
					t.Fatal("fixture")
				}
			case "line":
				m.Locations[0].Line = 99
			}
			if which == "traversal" || which == "duplicate" || which == "line" {
				b, _ := json.Marshal(m)
				if os.WriteFile(filepath.Join(root, enrollment.Manifest.Path), b, 0600) != nil {
					t.Fatal("fixture")
				}
				enrollment.Manifest.Digest = digest(b)
			}
			if _, e := prepareSource(root, enrollment, plan); e == nil {
				t.Fatal("unsafe map accepted")
			}
		})
	}
}

func futureReport(t *testing.T, raw []byte, ss *sourceSnapshot, entry sourceEntry) (*enrollment, report) {
	t.Helper()
	a := &enrollment{Catalog: Catalog{ID: "basic", Profile: "basic", ContentDigest: digest(nil)}, rules: map[string]Rule{"common.name": {ID: "common.name", Severity: "medium"}}}
	o := map[string]any{"resource_address": entry.Address, "attribute": entry.Attribute, "status": "fail", "message": "The planned name does not use the required prefix."}
	f := map[string]any{}
	for k, v := range o {
		f[k] = v
	}
	f["rule_id"] = "common.name"
	f["severity"] = "medium"
	f["profile"] = "basic"
	f["finding_id"] = digest([]byte("id"))
	f["reason"] = o["message"]
	f["source_mapping"] = "mapped"
	f["location"] = location{URI: entry.URI, Line: entry.Line}
	f["source_provenance"] = SourceProvenance{Status: "mapped", Kind: "operator_supplied_attribute", Reason: "exact_metadata"}
	v := map[string]any{"schema_version": "1", "evaluation_status": "completed", "profile": "basic", "policy_source": map[string]any{"content_digest": digest(nil)}, "plan_digest": digest(raw), "source_map_digest": ss.digest, "checks": []any{map[string]any{"rule_id": "common.name", "status": "fail", "finding_count": 1, "observations": []any{o}}}, "summary": Summary{Evaluated: 1, Failed: 1, BySeverity: map[string]int{"critical": 0, "high": 0, "medium": 1, "low": 0, "info": 0}}, "findings": []any{f}}
	b, _ := json.Marshal(v)
	var r report
	if json.Unmarshal(b, &r) != nil {
		t.Fatal("fixture")
	}
	return a, r
}

func TestFutureProvenanceReportAndSARIF(t *testing.T) {
	raw := []byte("{}")
	root, enrollment, m := sourceFixture(t, raw)
	ss, e := prepareSource(root, enrollment, raw)
	if e != nil {
		t.Fatal(e)
	}
	a, r := futureReport(t, raw, ss, m.Locations[0])
	in := Input{Kind: "plan"}
	result, items, e := projectWithSource(r, a, in, raw, ss)
	if e != nil || result.SourceMapDigest != ss.digest || len(items) != 1 || items[0].Location == nil || !items[0].AddressRedacted || items[0].Provenance.Reason != "exact_metadata" {
		t.Fatalf("source projection %v", e)
	}
	b, _ := json.Marshal(items)
	for _, secret := range []string{"PRIVATE_SOURCE_CANARY", m.Locations[0].Address, root} {
		if bytes.Contains(b, []byte(secret)) {
			t.Fatal("private source leaked")
		}
	}
	if _, _, e := project(r, a, in, raw); e == nil {
		t.Fatal("future contract accepted without enrollment")
	}
	var sc sidecar
	sc.Schema = "https://docs.oasis-open.org/sarif/sarif/v2.1.0/errata01/os/schemas/sarif-schema-2.1.0.json"
	sc.Version = "2.1.0"
	sc.Runs = []sarifRun{{}}
	run := &sc.Runs[0]
	run.Tool.Driver.Name = "IaC Policy Gate"
	run.Tool.Driver.Rules = append(run.Tool.Driver.Rules, struct {
		ID string `json:"id"`
	}{"common.name"})
	run.Properties.Summary = result.Summary
	run.Properties.Profile = result.GateProfile
	run.Properties.Plan = result.InputDigest
	run.Properties.Source.Digest = result.ContentDigest
	run.Properties.SourceMapDigest = ss.digest
	run.Properties.Mapped = 1
	var sr sarifResult
	sr.Rule = items[0].Rule
	sr.Level = "warning"
	sr.Properties.ID = items[0].ID
	sr.Properties.Severity = items[0].Severity
	sr.Properties.Mapping = "mapped"
	sr.Properties.Provenance = items[0].Provenance
	l, _ := json.Marshal([]any{map[string]any{"physicalLocation": map[string]any{"artifactLocation": map[string]any{"uri": items[0].Location.URI}, "region": map[string]any{"startLine": items[0].Location.Line}}}})
	if json.Unmarshal(l, &sr.Locations) != nil {
		t.Fatal("fixture")
	}
	sr.Message.Text = "PRIVATE_SOURCE_CANARY"
	sr.Properties.Resource = m.Locations[0].Address
	run.Results = []sarifResult{sr}
	b, _ = json.Marshal(sc)
	export, e := safeSARIF(b, result, items)
	if e != nil || bytes.Contains(export, []byte("PRIVATE_SOURCE_CANARY")) || bytes.Contains(export, []byte(m.Locations[0].Address)) {
		t.Fatal("safe export refused or leaked")
	}
	run.Results[0].Locations[0].Physical.Region.Line++
	b, _ = json.Marshal(sc)
	if _, e := safeSARIF(b, result, items); e == nil {
		t.Fatal("sidecar line mismatch accepted")
	}
	r.SourceMapDigest = digest(nil)
	if _, _, e := projectWithSource(r, a, in, raw, ss); e == nil {
		t.Fatal("stale map identity accepted")
	}
}
