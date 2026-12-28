package gate

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestAdoptionGuidance(t *testing.T) {
	s := &Service{cfg: Config{Inputs: map[string]Input{
		"plan": {Path: "private/path.json", Kind: "plan", Profiles: []string{"z", "a", "a"}},
		"iam":  {Path: "secret/iam.json", Kind: "identity", Profiles: []string{"a"}},
	}}, cap: Capabilities{Plan: true, IAM: true}, profiles: map[string]*enrollment{
		"a": {Catalog: Catalog{ID: "a", Rules: []Rule{{ID: "common.input"}}, Packs: map[string]string{"common": "1.0.0"}}},
		"z": {Catalog: Catalog{ID: "z", Deployment: true}},
	}}
	out, err := s.reviewInput(context.Background(), EntryInput{"plan"})
	if err != nil || out.EvaluationTool != "evaluate_plan" || out.SourceMapping != "UnavailableForPinnedPlanContract" || len(out.Profiles) != 2 || out.Profiles[0].ID != "a" || out.Profiles[0].RuleCount != 1 || !out.Profiles[1].DeploymentDecision {
		t.Fatalf("bad guide %+v %v", out, err)
	}
	raw, _ := json.Marshal(out)
	if strings.Contains(string(raw), "private/path") {
		t.Fatal("private path leaked")
	}
	iam, err := s.reviewInput(t.Context(), EntryInput{"iam"})
	if err != nil || iam.EvaluationTool != "evaluate_iam" || iam.SourceMapping != "VerifiedJSONStatementLinesWhenAvailable" {
		t.Fatal("invalid IAM guide")
	}
	for _, v := range []string{"../../etc/passwd", "undefined", "https://example.invalid/source.json"} {
		if _, e := s.reviewInput(t.Context(), EntryInput{v}); e != forbidden {
			t.Fatal("unknown input was accepted")
		}
	}
}

func TestSummaryCountsAndExpiry(t *testing.T) {
	s := &Service{reviews: map[string]*review{}}
	id := s.store([]Finding{
		{Rule: "a", Severity: "high", Status: "fail", Mapping: "mapped", Location: &location{"main.tf", 2}},
		{Rule: "a", Severity: "high", Status: "indeterminate"},
		{Rule: "b", Severity: "medium", Status: "fail", Mapping: "unmapped", Provenance: &SourceProvenance{Status: "partial", Reason: "resource_only"}},
		{Rule: "b", Severity: "medium", Status: "fail", Mapping: "unmapped"},
	}, nil)
	out, err := s.summarizeReview(t.Context(), ReviewInput{id})
	if err != nil || out.Findings != 3 || out.Indeterminate != 1 || out.Mapped != 1 || out.Partial != 1 || out.Unmapped != 1 || len(out.Rules) != 2 || out.Rules[0].Indeterminate != 1 || out.Rules[1].Findings != 2 {
		t.Fatalf("unexpected summary %+v %v", out, err)
	}
	if _, e := s.summarizeReview(t.Context(), ReviewInput{"nonexistent"}); e != stale {
		t.Fatal("foreign review accepted")
	}
}
