package gate

import (
	"context"
	"maps"
	"slices"
)

type EntryInput struct {
	Input string `json:"input" jsonschema:"Enrolled input ID only."`
}
type ProfileChoice struct {
	ID                 string            `json:"id"`
	RuleCount          int               `json:"ruleCount"`
	DeploymentDecision bool              `json:"deploymentDecisionConfigured"`
	Advisory           bool              `json:"advisoryConfigured"`
	Packs              map[string]string `json:"packs,omitempty"`
}
type EntryGuide struct {
	Input          string          `json:"input"`
	Kind           string          `json:"kind"`
	EvaluationTool string          `json:"evaluationTool"`
	Profiles       []ProfileChoice `json:"profiles"`
	SourceMapping  string          `json:"sourceMapping"`
	Steps          []string        `json:"steps"`
}

// Discovery exposes only enrolled identifiers and reviewed metadata. Never
// attempt to generate a plan, find another file, select a default policy, or
// suggest approval based on the presentation.
func (s *Service) reviewInput(_ context.Context, q EntryInput) (EntryGuide, error) {
	in, ok := s.cfg.Inputs[q.Input]
	if !ok {
		return EntryGuide{}, forbidden
	}
	if (in.Kind == "plan" && !s.cap.Plan) || (in.Kind != "plan" && !s.cap.IAM) {
		return EntryGuide{}, unsupported
	}
	out := EntryGuide{Input: q.Input, Kind: in.Kind, EvaluationTool: "evaluate_plan", SourceMapping: "UnavailableForPinnedPlanContract",
		Profiles: []ProfileChoice{},
		Steps: []string{
			"Choose an enrolled profile based on the selected rules and your review objective; use describe_rule for individual rules.",
			"Evaluate this enrolled input and first inspect the actual status and exitCode. Stop on TechnicalError.",
			"Use summarize_review and explain_findings for failures, unknown evidence and reviewed remediation; absent evidence is not a pass.",
			"Read the reported deploymentDecision only when configured; it never authorizes deployment. Correct source in the normal engineering workflow and rerun a newly reviewed input.",
		}}
	if in.Kind != "plan" {
		out.EvaluationTool = "evaluate_iam"
		out.SourceMapping = "VerifiedJSONStatementLinesWhenAvailable"
		out.Steps[3] = "Standalone IAM review is not effective permission analysis and provides no deployment decision. Review any proposed changes through the normal engineering process."
	} else if s.cap.SourceMap {
		out.SourceMapping = "NoEnrolledSourceMap"
		if in.SourceMap != nil {
			out.SourceMapping = "OperatorSuppliedMetadataWhenVerified"
		}
	}
	for _, id := range slices.Compact(slices.Sorted(slices.Values(in.Profiles))) {
		a, ok := s.profiles[id]
		if !ok {
			return EntryGuide{}, unsupported
		}
		out.Profiles = append(out.Profiles, ProfileChoice{ID: id, RuleCount: len(a.Rules), DeploymentDecision: a.Deployment, Advisory: a.Advisory, Packs: a.Packs})
	}
	return out, nil
}

type RuleCounts struct {
	Rule          string `json:"rule"`
	Severity      string `json:"severity"`
	Findings      int    `json:"findings"`
	Indeterminate int    `json:"indeterminateObservations"`
}
type ReviewSummary struct {
	Findings      int          `json:"findings"`
	Indeterminate int          `json:"indeterminateObservations"`
	Mapped        int          `json:"mappedFindings"`
	Partial       int          `json:"partialFindings"`
	Unmapped      int          `json:"unmappedFindings"`
	Rules         []RuleCounts `json:"rules"`
	Limitations   []string     `json:"limitations"`
}

// All counts derive from the immutable projected observations of one session.
// No deployment outcome is inferred, and counts do not invent coverage.
func (s *Service) summarizeReview(_ context.Context, q ReviewInput) (ReviewSummary, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expire()
	r, ok := s.reviews[q.ID]
	if !ok {
		return ReviewSummary{}, stale
	}
	out := ReviewSummary{Rules: []RuleCounts{}, Limitations: []string{
		"Only failed and indeterminate observations returned by the evaluated profile are summarized.",
		"Unmapped and partial findings do not have a verified clickable source location; an operator-supplied location is metadata, not proof of Terraform source origin.",
		"These counts are not a deployment decision, approval, runtime compliance assessment, or proof of effective IAM permissions.",
	}}
	counts := map[string]RuleCounts{}
	for _, f := range r.items {
		c := counts[f.Rule]
		c.Rule, c.Severity = f.Rule, f.Severity
		switch f.Status {
		case "indeterminate":
			c.Indeterminate++
			out.Indeterminate++
		case "fail":
			c.Findings++
			out.Findings++
			switch {
			case f.Mapping == "mapped" && f.Location != nil:
				out.Mapped++
			case f.Provenance != nil && f.Provenance.Status == "partial":
				out.Partial++
			default:
				out.Unmapped++
			}
		}
		counts[f.Rule] = c
	}
	for _, id := range slices.Sorted(maps.Keys(counts)) {
		out.Rules = append(out.Rules, counts[id])
	}
	return out, nil
}
