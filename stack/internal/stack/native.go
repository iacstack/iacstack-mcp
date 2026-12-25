package stack

import (
	"encoding/json"
	"math"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const bundleSHA = "4c62eccfcdbca44203a382d88a0aa4dbacabc3c3e5b5434443d802139d753c8c"
const consentV2 = "iacstack-mcp/consent/v2"

var pinPattern = regexp.MustCompile("^[a-f0-9]{64}$")

// NativeProfile is provisioned by the operator per authorized target.
// Discovery alone cannot opt a legacy installation into a new writer.
type NativeProfile struct {
	Bundle          string `json:"bundle"`
	Revision        string `json:"revision"`
	Controller      string `json:"controllerSHA256"`
	CRDs            string `json:"crdsSHA256"`
	Runner          string `json:"runnerSHA256"`
	Integration     string `json:"integrationHash"`
	Engine          string `json:"engine"`
	ReadersVerified bool   `json:"readersVerified"`
	Continuous      bool   `json:"continuous,omitempty"`
}

func (p *NativeProfile) valid() bool {
	return p != nil && p.Bundle == bundleSHA && p.ReadersVerified && opaque(p.Revision) && (p.Engine == "argo" || p.Engine == "tekton") && pinPattern.MatchString(p.Controller) && pinPattern.MatchString(p.CRDs) && pinPattern.MatchString(p.Runner) && pinPattern.MatchString(p.Integration)
}
func valueOK(x any, depth int, override bool) bool {
	if depth > 8 {
		return false
	}
	switch v := x.(type) {
	case bool:
		return true
	case string:
		return utf8.ValidString(v) && utf8.RuneCountInString(v) <= 256 && (!override || !strings.ContainsFunc(v, unicode.IsControl))
	case int64:
		return v >= -9007199254740991 && v <= 9007199254740991
	case float64:
		return math.Abs(v) <= 9007199254740991 && !(v == 0 && math.Signbit(v))
	case []any:
		for _, item := range v {
			if !valueOK(item, depth+1, override) {
				return false
			}
		}
		return v != nil
	case Object:
		for k, item := range v {
			if !utf8.ValidString(k) || override && strings.ContainsFunc(k, unicode.IsControl) || !valueOK(item, depth+1, override) {
				return false
			}
		}
		return v != nil
	}
	return false
}
func validInputs(v Object, override bool) bool {
	if v == nil || len(v) > 32 {
		return false
	}
	legacy, size := true, 0
	for k, x := range v {
		if !utf8.ValidString(k) || override && strings.ContainsFunc(k, unicode.IsControl) || !valueOK(x, 1, override) {
			return false
		}
		size += len(k)
		if s, ok := x.(string); ok {
			size += len(s)
		} else {
			legacy = false
			b, _ := json.Marshal(x)
			size += len(b)
		}
	}
	if override {
		return size <= 8192
	}
	raw, _ := json.Marshal(v)
	return len(raw) <= 32768 || legacy && len(raw) <= 65536
}
func safeKeys(v any) bool {
	switch x := v.(type) {
	case Object:
		for k, item := range x {
			if !keyPattern.MatchString(k) || protected.MatchString(strings.ReplaceAll(k, "_", "")) || k == "constructor" || k == "prototype" || !safeKeys(item) {
				return false
			}
		}
	case []any:
		for _, item := range x {
			if !safeKeys(item) {
				return false
			}
		}
	}
	return true
}
func sameJSON(a, b any) bool {
	aa, e := json.Marshal(a)
	bb, f := json.Marshal(b)
	return e == nil && f == nil && string(aa) == string(bb)
}
func includesValue(items []any, value any) bool {
	for _, v := range items {
		if sameJSON(v, value) {
			return true
		}
	}
	return false
}
func validateRun(spec Object, g Grant, values Object) error {
	if g.Native == nil {
		legacy := map[string]string{}
		for k, v := range values {
			s, ok := v.(string)
			if !ok {
				return Invalid
			}
			legacy[k] = s
		}
		return validateOverrides(spec, g, legacy)
	}
	if !g.Native.valid() {
		return Unsupported
	}
	if values == nil {
		values = Object{}
	}
	if !validInputs(values, true) || !safeKeys(values) {
		return Invalid
	}
	effective := Object{}
	if base, ok := spec["inputs"]; ok && (base == nil || !validInputs(obj(spec, "inputs"), false)) {
		return Invalid
	}
	for k, v := range obj(spec, "inputs") {
		effective[k] = v
	}
	for k, v := range values {
		if !includesValue(g.Typed[k], v) {
			return Forbidden
		}
		rule := obj(obj(spec, "allowedOverrides"), k)
		choices := arr(rule, "enum")
		current := effective[k]
		if current == nil || len(choices) > 16 {
			return Invalid
		}
		raw, _ := json.Marshal(current)
		next, _ := json.Marshal(v)
		category := func(c byte) byte {
			switch c {
			case 't', 'f':
				return 'b'
			case '[', '{', '"':
				return c
			}
			return 'n'
		}
		if category(raw[0]) != category(next[0]) {
			return Invalid
		}
		if text, ok := v.(string); ok {
			pattern := str(rule, "pattern")
			if pattern == "" && len(choices) == 0 || len(choices) > 0 && !includesValue(choices, v) {
				return Invalid
			}
			if limit := num(rule, "maxLength"); rule["maxLength"] != nil && (limit < 1 || limit > 256 || int64(utf8.RuneCountInString(text)) > limit) {
				return Invalid
			}
			if pattern != "" {
				re, e := regexp.Compile("^(?:" + pattern + ")$")
				if e != nil || !re.MatchString(text) || utf8.RuneCountInString(pattern) > 128 {
					return Invalid
				}
			}
		} else if !includesValue(choices, v) || rule["pattern"] != nil || rule["maxLength"] != nil {
			return Invalid
		}
		effective[k] = v
	}
	if !validInputs(effective, false) {
		return Invalid
	}
	return nil
}

func (r Review) ValidContract() bool {
	if r.Contract == consentV2 {
		if r.Proposal.Overrides != nil && (!validInputs(r.Proposal.Overrides, true) || !safeKeys(r.Proposal.Overrides)) {
			return false
		}
		if r.Proposal.Kind == "check" {
			if len(r.Check) != 6 || r.Check["operation"] != "Check" || !pinPattern.MatchString(str(r.Check, "resolutionHash")) || !pinPattern.MatchString(str(r.Check, "intentHash")) || !valid(str(r.Check, "alias")) || r.Profile == nil || r.Check["integrationHash"] != r.Profile.Integration || !sameJSON(r.Check["stackRef"], runSpec(Review{Target: r.Target})["stackRef"]) {
				return false
			}
		}
		return r.Profile.valid() && (r.Proposal.Kind == "run" && r.Check == nil || r.Proposal.Kind == "check" && r.Check != nil && r.Proposal.Overrides == nil)
	}
	if r.Contract != "iacstack-mcp/consent/v1" || r.Profile != nil || r.Check != nil || r.Proposal.Kind == "check" {
		return false
	}
	for _, v := range r.Proposal.Overrides {
		if _, ok := v.(string); !ok {
			return false
		}
	}
	return true
}
