package gate

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

// Future source-map enrollment is operator-controlled. Each permitted file's
// relative public name and SHA-256 are pinned separately. Neither tool calls
// nor source-map contents may enlarge this list.
type SourceEnrollment struct {
	Manifest Pin   `json:"manifest"`
	Files    []Pin `json:"files"`
}

type SourceProvenance struct {
	Status string `json:"status"`
	Kind   string `json:"kind,omitempty"`
	Reason string `json:"reason"`
}

const maxSourceManifest = 256 << 10
const maxSourceFile = 1 << 20
const maxSourceTotal = 8 << 20

func validPin(p Pin, suffix string) bool {
	if !relative(p.Path) || !strings.HasSuffix(p.Path, suffix) || !digestPattern.MatchString(p.Digest) {
		return false
	}
	for _, part := range strings.Split(p.Path, "/") {
		if strings.HasPrefix(part, ".") {
			return false
		}
	}
	return true
}
func (e SourceEnrollment) valid() bool {
	if !validPin(e.Manifest, ".json") || len(e.Files) == 0 || len(e.Files) > 64 {
		return false
	}
	seen := map[string]bool{}
	for _, p := range e.Files {
		if !validPin(p, ".tf") || seen[p.Path] {
			return false
		}
		seen[p.Path] = true
	}
	return true
}

type sourceKey struct{ address, attribute string }
type sourceEntry struct {
	Address      string `json:"resource_address"`
	Attribute    string `json:"attribute,omitempty"`
	URI          string `json:"uri"`
	SourceDigest string `json:"source_digest"`
	Line         int    `json:"start_line"`
}
type sourceManifest struct {
	Schema    string        `json:"schema_version"`
	Plan      string        `json:"plan_digest"`
	Locations []sourceEntry `json:"locations"`
}
type sourceSnapshot struct {
	digest   string
	manifest []byte
	files    map[string][]byte
	entries  map[sourceKey]location
}

func prepareSource(root string, enrollment SourceEnrollment, plan []byte) (*sourceSnapshot, error) {
	if !absolute(root) || !enrollment.valid() {
		return nil, invalid
	}
	b, err := read(filepath.Join(root, enrollment.Manifest.Path), maxSourceManifest)
	if err != nil {
		return nil, err
	}
	if digest(b) != enrollment.Manifest.Digest {
		return nil, stale
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var manifest sourceManifest
	if dec.Decode(&manifest) != nil || dec.Decode(new(any)) != io.EOF || manifest.Schema != "1" || manifest.Locations == nil || len(manifest.Locations) > 512 {
		return nil, invalid
	}
	if manifest.Plan != digest(plan) {
		return nil, stale
	}
	pins := map[string]string{}
	for _, p := range enrollment.Files {
		pins[p.Path] = p.Digest
	}
	ss := &sourceSnapshot{digest: enrollment.Manifest.Digest, manifest: b, files: map[string][]byte{}, entries: map[sourceKey]location{}}
	total := 0
	for _, ent := range manifest.Locations {
		if ent.Address == "" || len(ent.Address) > 1024 || len(ent.Attribute) > 256 || !validPin(Pin{Path: ent.URI, Digest: ent.SourceDigest}, ".tf") || ent.Line < 1 {
			return nil, invalid
		}
		key := sourceKey{ent.Address, ent.Attribute}
		if _, exists := ss.entries[key]; exists {
			return nil, invalid
		}
		if pins[ent.URI] != ent.SourceDigest {
			return nil, forbidden
		}
		raw, ok := ss.files[ent.URI]
		if !ok {
			raw, err = read(filepath.Join(root, ent.URI), maxSourceFile)
			if err != nil {
				return nil, err
			}
			if digest(raw) != ent.SourceDigest {
				return nil, stale
			}
			total += len(raw)
			if total > maxSourceTotal {
				return nil, invalid
			}
			ss.files[ent.URI] = raw
		}
		if !utf8.Valid(raw) || bytes.IndexByte(raw, 0) >= 0 {
			return nil, invalid
		}
		lines := bytes.Count(raw, []byte("\n"))
		if raw[len(raw)-1] != '\n' {
			lines++
		}
		if ent.Line > lines {
			return nil, invalid
		}
		ss.entries[key] = location{URI: ent.URI, Line: ent.Line}
	}
	return ss, nil
}

func (s *sourceSnapshot) stage(dir string) error {
	if os.WriteFile(filepath.Join(dir, "source-map.json"), s.manifest, 0600) != nil || os.Mkdir(filepath.Join(dir, "source"), 0700) != nil {
		return unavailable
	}
	for name, b := range s.files {
		f := filepath.Join(dir, "source", name)
		if os.MkdirAll(filepath.Dir(f), 0700) != nil || os.WriteFile(f, b, 0600) != nil {
			return unavailable
		}
	}
	return nil
}

// Exact operator metadata is not Terraform-derived or semantic proof of
// source origin. Validate location and enum against the private snapshot.
// Resource-only fallback for an attribute never gains a clickable location.
func (s *sourceSnapshot) accept(address, attr, mapping string, loc *location, p *SourceProvenance) bool {
	if p == nil {
		return false
	}
	exact, exists := s.entries[sourceKey{address, attr}]
	_, resource := s.entries[sourceKey{address, ""}]
	if p.Status == "mapped" {
		kind := "operator_supplied_attribute"
		if attr == "" {
			kind = "operator_supplied_resource"
		}
		return exists && mapping == "mapped" && loc != nil && *loc == exact && p.Kind == kind && p.Reason == "exact_metadata"
	}
	if mapping != "unmapped" || loc != nil || p.Kind != "" {
		return false
	}
	switch p.Status {
	case "partial":
		return !exists && resource && attr != "" && p.Reason == "resource_only"
	case "unknown":
		// Gate may identify observations as non-resource targets, even if
		// an operator supplied metadata. It must not publish a location.
		return p.Reason == "not_plan_resource" || (!exists && !resource && slices.Contains([]string{"missing_metadata", "source_unverified"}, p.Reason))
	default:
		return false
	}
}
