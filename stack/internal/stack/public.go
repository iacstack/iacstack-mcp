package stack

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
)

const manager085 = "727441c925c7c8a6c0b2adb2643c34f81769977e02cadc29d316f88b561f92e5"
const crds085 = "4e3662d9d5b7949869375ac4f1a28b97d31cdca8288e83b5346d3de891e8c2cf"

type PublicGrant struct {
	UID           string           `json:"uid"`
	Outputs       map[string][]any `json:"outputs,omitempty"`
	ExecutionData map[string][]any `json:"executionData,omitempty"`
}

// Observations of the installed integration. These fields never grant access.
type ObservedCapabilities struct {
	Engine   string `json:"engine"`
	Claim    string `json:"claimProtocol,omitempty"`
	Check    *bool  `json:"check,omitempty"`
	Retry    *bool  `json:"retry,omitempty"`
	Approval *bool  `json:"managedApproval,omitempty"`
	Review   *bool  `json:"reviewDigest,omitempty"`
}

func observedCapabilities(o Object) *ObservedCapabilities {
	c := obj(obj(o, "status"), "capabilities")
	if c["version"] != "v1" || num(c, "generation") < 1 || num(c, "generation") != num(meta(o), "generation") || c["engine"] != "argo" && c["engine"] != "tekton" || !hash.MatchString(str(c, "intentHash")) || !hash.MatchString(str(c, "integrationHash")) {
		return nil
	}
	value := func(k string) *bool {
		if b, ok := c[k].(bool); ok {
			return &b
		}
		return nil
	}
	v := &ObservedCapabilities{Engine: str(c, "engine"), Check: value("check"), Retry: value("retry"), Approval: value("managedApproval"), Review: value("reviewDigest")}
	if c["claimProtocol"] == "ControllerClaimV1" {
		v.Claim = "ControllerClaimV1"
	}
	return v
}

func (c Config) validRelease() bool {
	if c.ControllerVersion != "" && c.ControllerVersion != release085 {
		return false
	}
	if c.ControllerVersion == "" {
		if c.Operations != nil {
			for _, g := range c.Operations.Targets {
				if g.Native != nil || g.Check || g.Typed != nil {
					return false
				}
			}
		}
		return len(c.PublicData) == 0 && c.RetryContract != revision085
	}
	if c.RetryContract != "" && c.RetryContract != revision085 {
		return false
	}
	if c.Operations != nil {
		for _, grant := range c.Operations.Targets {
			if p := grant.Native; p != nil && (!p.valid() || p.Revision != revision085 || p.Controller != manager085 || p.CRDs != crds085) {
				return false
			}
		}
	}
	for name, g := range c.PublicData {
		if !valid(name) || !opaque(g.UID) || len(g.Outputs)+len(g.ExecutionData) == 0 {
			return false
		}
		for idx, group := range []map[string][]any{g.Outputs, g.ExecutionData} {
			if len(group) > 32 {
				return false
			}
			for k, vs := range group {
				if !publicKey(k) || idx == 1 && strings.Contains(k, "-") || len(vs) == 0 || len(vs) > 16 {
					return false
				}
				for _, v := range vs {
					if !valueOK(v, 1, true) || !publicLiteral(v) {
						return false
					}
				}
			}
		}
	}
	return true
}

type Publication struct {
	State      string `json:"state"`
	ObservedAt string `json:"observedAt,omitempty"`
	Values     Object `json:"values,omitempty"`
}
type PublicView struct {
	Identity
	Outputs  Publication `json:"outputs"`
	Metadata Publication `json:"executionData"`
}

func (s *Service) public(ctx context.Context, q Target) (PublicView, error) {
	grant, ok := s.PublicData[q.Name]
	if !ok || s.ControllerVersion != release085 {
		return PublicView{}, Forbidden
	}
	o, e := s.get(ctx, stacks, q.Name)
	if e != nil {
		return PublicView{}, e
	}
	if uid(o) != grant.UID {
		return PublicView{}, Conflict
	}
	return PublicView{identity(o), publication(o, "outputs", "outputPublication", "Fresh", grant.Outputs), publication(o, "executionData", "executionDataPublication", "Collected", grant.ExecutionData)}, nil
}

func publication(o Object, key, receipt, state string, allow map[string][]any) Publication {
	p := Publication{State: "Withheld"}
	if len(allow) == 0 {
		return p
	}
	st, spec := obj(o, "status"), obj(o, "spec")
	x, pub := obj(st, "execution"), obj(st, receipt)
	r := row(o)
	if pub["state"] == "Unavailable" || pub["state"] == "Stale" {
		p.State = str(pub, "state")
		return p
	}
	if pub["version"] != "v1" || pub["state"] != state || pub["uid"] != r.UID || r.Generation < 1 || num(pub, "generation") != r.Generation ||
		num(st, "observedGeneration") != r.Generation || r.Current == nil || !*r.Current || r.State != "ready" || meta(o)["deletionTimestamp"] != nil || spec["suspend"] == true ||
		pub["revision"] != str(obj(meta(o), "annotations"), "iacstack.io/revision") || !opaque(str(x, "workflowUID")) || pub["workflowUID"] != x["workflowUID"] ||
		num(pub, "sequence") < 1 || num(pub, "sequence") != num(x, "sequence") || !hash.MatchString(str(pub, "intentHash")) || pub["intentHash"] != x["intentHash"] ||
		obj(x, "intent")["uid"] != r.UID || num(obj(x, "intent"), "generation") != r.Generation || obj(x, "intent")["revisionAnnotation"] != pub["revision"] ||
		x["phase"] != "Succeeded" || x["result"] != "Ready" || closure(x) != "Confirmed" || timestamp(x, "finishedAt") == "" || timestamp(pub, "observedAt") == "" {
		return p
	}
	data, decl := obj(st, key), arr(spec, key)
	if key == "outputs" && (digest(data) != str(pub, "sha256") || len(data) != len(decl) || !hash.MatchString(str(pub, "definitionDigest")) || pub["definitionDigest"] != x["definitionDigest"]) {
		return p
	}
	values := Object{}
	for k, options := range allow {
		v, ok := data[k]
		if !ok || !slices.Contains(decl, any(k)) || !valueOK(v, 1, true) || !publicLiteral(v) || !includesValue(options, v) {
			continue
		}
		b, _ := json.Marshal(v)
		if len(b) <= 2048 {
			values[k] = v
		}
	}
	if len(values) > 0 {
		return Publication{state, timestamp(pub, "observedAt"), values}
	}
	return p
}
