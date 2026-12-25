package stack

import (
	"context"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// Grants are administrator-owned. Never accept a caller-provided actor,
// grant, endpoint, base input or issuer via MCP.
type Operations struct {
	Ledger        string           `json:"ledger"`
	Client        string           `json:"client"`
	ClientVersion string           `json:"clientVersion"`
	Reviewer      string           `json:"reviewerPublicKey"`
	Username      string           `json:"username"`
	UserUID       string           `json:"userUID"`
	Targets       map[string]Grant `json:"targets"`
}
type Grant struct {
	Check      bool                `json:"check,omitempty"`
	Native     *NativeProfile      `json:"native,omitempty"`
	Typed      map[string][]any    `json:"typedOverrides,omitempty"`
	Retry      bool                `json:"retry,omitempty"`
	UID        string              `json:"uid"`
	Generation int64               `json:"generation"`
	Revision   string              `json:"revision"`
	Reconcile  bool                `json:"reconcile"`
	Run        bool                `json:"run"`
	Overrides  map[string][]string `json:"overrides"`
	Impact     string              `json:"impact"`
}

func (c *Operations) key() ed25519.PublicKey {
	b, e := base64.StdEncoding.Strict().DecodeString(c.Reviewer)
	if e != nil {
		return nil
	}
	v, e := x509.ParsePKIXPublicKey(b)
	if e != nil {
		return nil
	}
	k, _ := v.(ed25519.PublicKey)
	return k
}
func (c *Operations) validate() bool {
	if !filepath.IsAbs(c.Ledger) {
		return false
	}
	if !opaque(c.Client) || !opaque(c.ClientVersion) || c.Username == "" || !opaque(c.UserUID) || len(c.key()) != ed25519.PublicKeySize || len(c.Targets) == 0 {
		return false
	}
	for n, g := range c.Targets {
		if !valid(n) || !opaque(g.UID) || g.Generation <= 0 || g.Revision != "" && !opaque(g.Revision) || !g.Run && !g.Reconcile && !g.Retry && !g.Check || (g.Check || g.Native != nil || g.Typed != nil) && !g.Native.valid() || len(g.Impact) < 1 || len(g.Impact) > 240 {
			return false
		}
	}
	return true
}
func (s *Service) review(ctx context.Context, group, resource, kind string, spec Object) (Object, error) {
	g := schema.GroupVersionResource{Group: group, Version: "v1", Resource: resource}
	o, e := s.api.Resource(g).Create(ctx, &unstructured.Unstructured{Object: Object{"apiVersion": group + "/v1", "kind": kind, "spec": spec}}, metav1.CreateOptions{})
	if e != nil {
		return nil, classify(e)
	}
	if o.GetKind() != kind || o.GetAPIVersion() != group+"/v1" {
		return nil, Unsupported
	}
	return obj(o.Object, "status"), nil
}
func (s *Service) authorize(ctx context.Context, p Proposal) error {
	st, e := s.review(ctx, "authentication.k8s.io", "selfsubjectreviews", "SelfSubjectReview", Object{})
	if e != nil {
		return e
	}
	user := obj(st, "userInfo")
	if str(user, "username") != s.Operations.Username || str(user, "uid") != s.Operations.UserUID || s.Operations.UserUID == "" {
		return Forbidden
	}
	res, verb, n := runs, "create", ""
	if p.Kind == "reconcile" {
		res, verb, n = slots, "patch", p.Stack
	} else if p.Kind == "retry" {
		res = retries
	} else if p.Kind == "check" {
		res = checks
	}
	a := Object{"namespace": s.Namespace, "group": group, "version": "v1alpha1", "resource": res.Resource, "name": n, "verb": verb}
	st, e = s.review(ctx, "authorization.k8s.io", "selfsubjectaccessreviews", "SelfSubjectAccessReview", Object{"resourceAttributes": a})
	if e != nil {
		return e
	}
	if st["allowed"] != true || st["denied"] == true || str(st, "evaluationError") != "" {
		return Forbidden
	}
	return nil
}

var keyPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,63}$`)
var protected = regexp.MustCompile(`(?i)(credential|password|secret|token|approval|authorization|accesskey|privatekey|apikey|backend|state|workflow|serviceaccount|namespace|policy|revision|source|destroy|command|script|shell|tfargs|image|alias|repository|endpoint|module|version|rolearn|kubeconfig)`)
var parameter = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,255}$`)

func validateOverrides(spec Object, policy Grant, values map[string]string) error {
	rules := obj(spec, "allowedOverrides")
	inputs := obj(spec, "inputs")
	if len(values) > 32 || len(rules) > 32 {
		return Invalid
	}
	size := 0
	for k, v := range values {
		size += len(k) + len(v)
		if !keyPattern.MatchString(k) || protected.MatchString(strings.ReplaceAll(k, "_", "")) || !parameter.MatchString(v) || size > 8192 {
			return Invalid
		}
		if !slices.Contains(policy.Overrides[k], v) {
			return Forbidden
		}
		rule := obj(rules, k)
		enum := arr(rule, "enum")
		pat := str(rule, "pattern")
		if _, ok := inputs[k].(string); !ok || len(enum) == 0 && pat == "" || len(enum) > 16 || utf8.RuneCountInString(pat) > 128 {
			return Invalid
		}
		if _, present := rule["maxLength"]; present && (num(rule, "maxLength") < int64(len(v)) || num(rule, "maxLength") > 256) {
			return Invalid
		}
		if len(enum) > 0 && !slices.Contains(enum, any(v)) {
			return Invalid
		}
		if pat != "" {
			re, e := regexp.Compile("^(?:" + pat + ")$")
			if e != nil || !re.MatchString(v) {
				return Invalid
			}
		}
	}
	return nil
}

// ParseKey is used only by the independent human confirmation command.
func ParseKey(b []byte) (ed25519.PrivateKey, error) {
	block, _ := pem.Decode(b)
	if block == nil {
		return nil, Invalid
	}
	v, e := x509.ParsePKCS8PrivateKey(block.Bytes)
	if e != nil {
		return nil, Invalid
	}
	k, ok := v.(ed25519.PrivateKey)
	if !ok {
		return nil, Invalid
	}
	return k, nil
}
