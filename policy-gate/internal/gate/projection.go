package gate

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
)

func randomID() string { return rand.Text() }

var levels = []string{"critical", "high", "medium", "low", "info"}

// These are the public wire fields consumed by the adapter. Never return a
// decoded CLI object or generic user-controlled field to an MCP client.
type Summary struct {
	Evaluated     int            `json:"rules_evaluated"`
	Passed        int            `json:"rules_passed"`
	Failed        int            `json:"rules_failed"`
	NotApplicable int            `json:"rules_not_applicable"`
	Indeterminate int            `json:"rules_indeterminate"`
	BySeverity    map[string]int `json:"findings_by_severity"`
}
type report struct {
	Schema          string `json:"schema_version"`
	Status          string `json:"evaluation_status"`
	Error           string `json:"error"`
	Profile         string `json:"profile"`
	Plan            string `json:"plan_digest"`
	SourceMapDigest string `json:"source_map_digest"`
	Document        string `json:"document_digest"`
	Kind            string `json:"document_kind"`
	Source          struct {
		Digest string            `json:"content_digest"`
		Packs  map[string]string `json:"packs"`
	} `json:"policy_source"`
	Summary *Summary `json:"summary"`
	Checks  []struct {
		Rule         string        `json:"rule_id"`
		Status       string        `json:"status"`
		Failed       int           `json:"finding_count"`
		Unknown      int           `json:"indeterminate_count"`
		Observations []observation `json:"observations"`
	} `json:"checks"`
	Findings []struct {
		ID         string            `json:"finding_id"`
		Profile    string            `json:"profile"`
		Mapping    string            `json:"source_mapping"`
		Location   *location         `json:"location"`
		Provenance *SourceProvenance `json:"source_provenance"`
		Rule       string            `json:"rule_id"`
		Severity   string            `json:"severity"`
		Reason     string            `json:"reason"`
		observation
	} `json:"findings"`
	Advisory *struct {
		Recommendation string `json:"recommendation"`
		Policy         struct {
			Digest string `json:"digest"`
		} `json:"policy"`
	} `json:"advisory"`
	Decision *struct {
		Action  string `json:"action"`
		Reason  string `json:"reason"`
		Policy  string `json:"policy_digest"`
		Context string `json:"context_digest"`
	} `json:"deployment_decision"`
}
type location struct {
	URI  string `json:"uri"`
	Line int    `json:"start_line"`
}
type observation struct {
	Address   string    `json:"resource_address"`
	Status    string    `json:"status"`
	Attribute string    `json:"attribute"`
	Message   string    `json:"message"`
	Remedy    string    `json:"remediation"`
	Evidence  *Evidence `json:"evidence"`
}
type Evidence struct {
	Kind      string `json:"document_type"`
	Index     *int   `json:"statement_index,omitempty"`
	Action    string `json:"action,omitempty"`
	Condition string `json:"condition,omitempty"`
}
type Finding struct {
	ID              string            `json:"findingId,omitempty"`
	Rule            string            `json:"rule"`
	Status          string            `json:"status"`
	Severity        string            `json:"severity"`
	Resource        string            `json:"resource"`
	AddressRedacted bool              `json:"addressRedacted"`
	Attribute       string            `json:"attribute,omitempty"`
	Evidence        *Evidence         `json:"evidence,omitempty"`
	Reason          string            `json:"reason,omitempty"`
	Remediation     string            `json:"remediation,omitempty"`
	Mapping         string            `json:"sourceMapping,omitempty"`
	Location        *location         `json:"location,omitempty"`
	Provenance      *SourceProvenance `json:"sourceProvenance,omitempty"`
}

// Keep arbitrary text, keys of indexed resources, condition values and
// private service names out of both the client and the exported artifact.
var attributes = regexp.MustCompile(`^(bucket|name|tags(\.(owner|environment))?|labels(\.owner)?|replicas|input|source|Statement|policy|policy_arn|assume_role_policy|inline_policy\[[0-9]{1,5}\]\.policy|block_public_policy)$`)

func sanitize(o observation, r Rule, in Input, refs map[string]string) Finding {
	f := Finding{Rule: r.ID, Severity: r.Severity, Status: o.Status, Resource: o.Address}
	if !slices.Contains(in.PublicAddresses, o.Address) && !(in.Kind != "plan" && o.Address == "iam.document") {
		if refs[o.Address] == "" {
			refs[o.Address] = fmt.Sprintf("resource-%d", len(refs)+1)
		}
		f.Resource = refs[o.Address]
		f.AddressRedacted = true
	}
	if attributes.MatchString(o.Attribute) {
		f.Attribute = o.Attribute
	}
	if ev := o.Evidence; ev != nil && slices.Contains([]string{"identity", "resource", "trust"}, ev.Kind) {
		x := Evidence{Kind: ev.Kind}
		if ev.Index != nil && *ev.Index >= 0 && *ev.Index < 1000000 {
			x.Index = ev.Index
		}
		if slices.Contains([]string{"*", "iam:*", "s3:*", "ec2:*", "dynamodb:*", "organizations:*", "iam:passrole", "iam:createaccesskey", "s3:getobject", "s3:putobject", "s3:deleteobject"}, ev.Action) {
			x.Action = ev.Action
		}
		if slices.Contains([]string{"absent", "present", "restricted", "unrestricted", "unclassified"}, ev.Condition) {
			x.Condition = ev.Condition
		}
		f.Evidence = &x
	}
	if safeReasons[o.Message] {
		f.Reason = o.Message
	}
	if f.Status == "fail" {
		f.Remediation = safeHint(r.ID, o.Remedy)
	}
	return f
}

func project(r report, a *enrollment, in Input, raw []byte) (Evaluation, []Finding, error) {
	return projectWithSource(r, a, in, raw, nil)
}

func projectWithSource(r report, a *enrollment, in Input, raw []byte, source *sourceSnapshot) (Evaluation, []Finding, error) {
	var zero Evaluation
	if source != nil {
		if in.Kind != "plan" || r.SourceMapDigest != source.digest {
			return zero, nil, stale
		}
	} else if r.SourceMapDigest != "" {
		return zero, nil, unsupported
	}
	if r.Schema != "1" || r.Status != "completed" || r.Error != "" || r.Profile != a.Profile || r.Source.Digest != a.ContentDigest || !maps.Equal(r.Source.Packs, a.Packs) || r.Summary == nil || r.Findings == nil || len(r.Checks) != len(a.rules) || len(r.Findings) > 512 {
		return zero, nil, unsupported
	}
	out := Evaluation{Status: "Completed", Kind: in.Kind, Profile: a.ID, GateProfile: r.Profile, Packs: a.Packs, InputDigest: digest(raw), ContentDigest: a.ContentDigest, Summary: r.Summary, Findings: new(len(r.Findings)), Unresolved: new(int)}
	if source != nil {
		out.SourceMapDigest = source.digest
	}
	if in.Kind == "plan" {
		if r.Plan != out.InputDigest || r.Document != "" || r.Kind != "" {
			return zero, nil, stale
		}
	} else if r.Document != out.InputDigest || r.Kind != in.Kind || r.Plan != "" || r.Decision != nil {
		return zero, nil, stale
	}
	if a.Deployment != (r.Decision != nil) || a.Advisory != (r.Advisory != nil) {
		return zero, nil, unsupported
	}
	if d := r.Decision; d != nil {
		if !slices.Contains([]string{"Allow", "RequireApproval", "Deny"}, d.Action) || d.Policy != a.profile.DeployPolicy.Digest || d.Context != a.profile.DeployContext.Digest {
			return zero, nil, unsupported
		}
		out.Decision = d.Action
		switch d.Reason {
		case "Critical or high finding, or blocking advisory.", "At least one required check could not be evaluated conclusively.", "Destruction or replacement requires explicit review.", "The covered, low-risk UAT change may proceed.", "Change falls outside the automatic UAT path.":
			out.DecisionReason = d.Reason
		}
		out.PolicyDigest = d.Policy
		out.ContextDigest = d.Context
	}
	if v := r.Advisory; v != nil {
		if !slices.Contains([]string{"pass", "warn", "deny"}, v.Recommendation) || a.profile.Advisory.Digest != v.Policy.Digest {
			return zero, nil, unsupported
		}
		out.Advisory = v.Recommendation
		out.AdvisoryDigest = v.Policy.Digest
	}
	// Validate consistency without deriving a deployment decision from counts.
	counts := Summary{BySeverity: map[string]int{}}
	for _, severity := range levels {
		counts.BySeverity[severity] = 0
	}
	seen := map[string]bool{}
	seenID := map[string]bool{}
	refs := map[string]string{}
	items := []Finding{}
	idx := 0
	lines := bytes.Count(raw, []byte("\n")) + 1
	for _, c := range r.Checks {
		rule, ok := a.rules[c.Rule]
		if !ok || seen[c.Rule] || c.Observations == nil {
			return zero, nil, unsupported
		}
		seen[c.Rule] = true
		counts.Evaluated++
		unknown, failed := 0, 0
		for _, o := range c.Observations {
			if o.Address == "" {
				return zero, nil, unsupported
			}
			if o.Status == "pass" {
				continue
			}
			if len(items) >= 512 {
				return zero, nil, unsupported
			}
			item := sanitize(o, rule, in, refs)
			switch o.Status {
			case "fail":
				if idx >= len(r.Findings) {
					return zero, nil, unsupported
				}
				f := r.Findings[idx]
				if f.Rule != c.Rule || f.Severity != rule.Severity || f.Profile != r.Profile || !digestPattern.MatchString(f.ID) || seenID[f.ID] || f.Reason != o.Message || !reflect.DeepEqual(f.observation, o) {
					return zero, nil, unsupported
				}
				seenID[f.ID] = true
				item.ID = f.ID
				item.Mapping = f.Mapping
				if source != nil {
					if !source.accept(o.Address, o.Attribute, f.Mapping, f.Location, f.Provenance) {
						return zero, nil, unsupported
					}
					item.Location, item.Provenance = f.Location, f.Provenance
				} else if f.Provenance != nil {
					return zero, nil, unsupported
				} else if loc := f.Location; loc != nil {
					if in.Kind == "plan" || loc.URI != in.Path || loc.Line < 1 || loc.Line > lines || f.Mapping != "mapped" || item.Evidence == nil || item.Evidence.Index == nil {
						return zero, nil, unsupported
					}
					item.Location = loc
				} else if f.Mapping != "unmapped" {
					return zero, nil, unsupported
				}
				counts.BySeverity[f.Severity]++
				failed++
				idx++
			case "indeterminate":
				unknown++
				(*out.Unresolved)++
			default:
				return zero, nil, unsupported
			}
			items = append(items, item)
		}
		if unknown != c.Unknown || failed != c.Failed {
			return zero, nil, unsupported
		}
		if unknown > 0 {
			counts.Indeterminate++
		}
		switch {
		case c.Status == "fail" && failed > 0:
			counts.Failed++
		case c.Status == "indeterminate" && unknown > 0 && failed == 0:
		case c.Status == "pass" && unknown+failed == 0 && len(c.Observations) > 0:
			counts.Passed++
		case c.Status == "not_applicable" && len(c.Observations) == 0:
			counts.NotApplicable++
		default:
			return zero, nil, unsupported
		}
	}
	if idx != len(r.Findings) || !reflect.DeepEqual(counts, *r.Summary) {
		return zero, nil, unsupported
	}
	return out, items, nil
}
