package gate

import (
	"encoding/json"
	"maps"
	"reflect"
)

// Decode only the supported fields of the real sidecar. Never export the
// original messages, result properties, opaque URIs or extension objects.
type sidecar struct {
	Schema  string     `json:"$schema"`
	Version string     `json:"version"`
	Runs    []sarifRun `json:"runs"`
}
type sarifRun struct {
	Tool struct {
		Driver struct {
			Name  string `json:"name"`
			Rules []struct {
				ID string `json:"id"`
			} `json:"rules"`
		} `json:"driver"`
	} `json:"tool"`
	Results    []sarifResult `json:"results"`
	Properties struct {
		Summary         *Summary `json:"summary"`
		Profile         string   `json:"profile"`
		Plan            string   `json:"plan_digest,omitempty"`
		SourceMapDigest string   `json:"source_map_digest,omitempty"`
		Document        string   `json:"document_digest,omitempty"`
		Kind            string   `json:"document_kind,omitempty"`
		Source          struct {
			Digest string            `json:"content_digest"`
			Packs  map[string]string `json:"packs,omitempty"`
		} `json:"policy_source"`
		Mapped   int `json:"mapped"`
		Unmapped int `json:"unmapped"`
	} `json:"properties"`
}
type sarifResult struct {
	Rule    string `json:"ruleId"`
	Level   string `json:"level"`
	Message struct {
		Text string `json:"text"`
	} `json:"message"`
	Properties struct {
		ID         string            `json:"finding_id"`
		Severity   string            `json:"severity"`
		Resource   string            `json:"resource_address"`
		Attribute  string            `json:"attribute,omitempty"`
		Evidence   *Evidence         `json:"evidence,omitempty"`
		Mapping    string            `json:"source_mapping"`
		Hint       string            `json:"remediation,omitempty"`
		Provenance *SourceProvenance `json:"source_provenance,omitempty"`
	} `json:"properties"`
	Locations []struct {
		Physical struct {
			File struct {
				URI string `json:"uri"`
			} `json:"artifactLocation"`
			Region struct {
				Line int `json:"startLine"`
			} `json:"region"`
		} `json:"physicalLocation"`
	} `json:"locations,omitempty"`
}

func safeSARIF(b []byte, result Evaluation, items []Finding) ([]byte, error) {
	var doc sidecar
	if json.Unmarshal(b, &doc) != nil || doc.Version != "2.1.0" || len(doc.Runs) != 1 || doc.Schema != "https://docs.oasis-open.org/sarif/sarif/v2.1.0/errata01/os/schemas/sarif-schema-2.1.0.json" {
		return nil, invalid
	}
	r := &doc.Runs[0]
	p := &r.Properties
	if r.Tool.Driver.Name != "IaC Policy Gate" || r.Results == nil || result.Findings == nil || len(r.Results) != *result.Findings || !reflect.DeepEqual(p.Summary, result.Summary) || p.Profile != result.GateProfile || p.Source.Digest != result.ContentDigest || !maps.Equal(p.Source.Packs, result.Packs) {
		return nil, invalid
	}
	if p.SourceMapDigest != result.SourceMapDigest {
		return nil, invalid
	}
	if result.Kind == "plan" {
		if p.Plan != result.InputDigest || p.Document != "" || p.Kind != "" {
			return nil, invalid
		}
	} else if p.Document != result.InputDigest || p.Plan != "" || p.Kind != result.Kind {
		return nil, invalid
	}
	idx, mapped := 0, 0
	registry := map[string]bool{}
	for _, f := range items {
		if f.ID == "" {
			continue
		}
		if idx >= len(r.Results) {
			return nil, invalid
		}
		x := &r.Results[idx]
		idx++
		level := map[string]string{"critical": "error", "high": "error", "medium": "warning", "low": "note", "info": "note"}[f.Severity]
		if x.Level != level || x.Rule != f.Rule || x.Properties.ID != f.ID || x.Properties.Severity != f.Severity || x.Properties.Mapping != f.Mapping || !reflect.DeepEqual(x.Properties.Provenance, f.Provenance) {
			return nil, invalid
		}
		registry[x.Rule] = true
		if f.Location == nil {
			if len(x.Locations) != 0 {
				return nil, invalid
			}
		} else {
			if len(x.Locations) != 1 || x.Locations[0].Physical.File.URI != f.Location.URI || x.Locations[0].Physical.Region.Line != f.Location.Line {
				return nil, invalid
			}
			mapped++
		}
		x.Properties.Resource = f.Resource
		x.Properties.Attribute = f.Attribute
		x.Properties.Evidence = f.Evidence
		x.Properties.Hint = f.Remediation
		x.Message.Text = f.Resource + " failed " + f.Rule + "."
		if f.Reason != "" {
			x.Message.Text += " " + f.Reason
		}
	}
	if idx != len(r.Results) || p.Mapped != mapped || p.Unmapped != idx-mapped {
		return nil, invalid
	}
	for _, v := range r.Tool.Driver.Rules {
		if !registry[v.ID] {
			return nil, invalid
		}
		delete(registry, v.ID)
	}
	if len(registry) != 0 {
		return nil, invalid
	}
	return json.Marshal(doc)
}
