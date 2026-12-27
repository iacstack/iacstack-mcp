package stack

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

type Object = map[string]any
type Code string

func (c Code) Error() string { return string(c) }

const (
	Invalid         Code = "InvalidInput"
	Forbidden       Code = "Forbidden"
	Missing         Code = "NotFound"
	Unsupported     Code = "Unsupported"
	Unavailable     Code = "Unavailable"
	Conflict        Code = "Stale/Conflict"
	UnknownDelivery Code = "DeliveryUnknown"
)

func classify(err error) Code {
	var c Code
	switch {
	case errors.As(err, &c):
		return c
	case apierrors.IsForbidden(err), apierrors.IsUnauthorized(err):
		return Forbidden
	case apierrors.IsNotFound(err):
		return Missing
	case apierrors.IsAlreadyExists(err), apierrors.IsConflict(err), apierrors.IsResourceExpired(err):
		return Conflict
	case apierrors.IsInvalid(err), apierrors.IsBadRequest(err):
		return Invalid
	case apierrors.IsMethodNotSupported(err):
		return Unsupported
	}
	return Unavailable
}

const group = "iacstack.io"
const contract = group + "/v1alpha1"

var (
	pipelines = schema.GroupVersionResource{Group: "tekton.dev", Version: "v1", Resource: "pipelineruns"}
	tasks     = schema.GroupVersionResource{Group: "tekton.dev", Version: "v1", Resource: "taskruns"}
	customs   = schema.GroupVersionResource{Group: "tekton.dev", Version: "v1beta1", Resource: "customruns"}
	stacks    = schema.GroupVersionResource{Group: group, Version: "v1alpha1", Resource: "iacstacks"}
	slots     = schema.GroupVersionResource{Group: group, Version: "v1alpha1", Resource: "iacstackreconcilerequests"}
	runs      = schema.GroupVersionResource{Group: group, Version: "v1alpha1", Resource: "iacstackrunrequests"}
	workflows = schema.GroupVersionResource{Group: "argoproj.io", Version: "v1alpha1", Resource: "workflows"}
	pods      = schema.GroupVersionResource{Version: "v1", Resource: "pods"}
	checks    = schema.GroupVersionResource{Group: group, Version: "v1alpha1", Resource: "iacstackcheckrequests"}
	retries   = schema.GroupVersionResource{Group: group, Version: "v1alpha1", Resource: "iacstackretryrequests"}
	kinds     = map[schema.GroupVersionResource]string{pipelines: "PipelineRun", tasks: "TaskRun", customs: "CustomRun", checks: "IaCStackCheckRequest", stacks: "IaCStack", slots: "IaCStackReconcileRequest", runs: "IaCStackRunRequest", retries: "IaCStackRetryRequest", workflows: "Workflow", pods: "Pod"}
)

type Config struct {
	ControllerVersion string                 `json:"controllerVersion,omitempty"`
	PublicData        map[string]PublicGrant `json:"publicData,omitempty"`
	RetryContract     string                 `json:"retryContract,omitempty"`
	Operations        *Operations            `json:"operations,omitempty"`
	Cluster           string                 `json:"cluster"`
	Context           string                 `json:"context"`
	Namespace         string                 `json:"namespace"`
	WorkflowNamespace string                 `json:"workflowNamespace,omitempty"`
	Artifacts         []string               `json:"artifacts,omitempty"`
	Logs              bool                   `json:"logs,omitempty"`
}
type Service struct {
	Config
	pending approvals
	api     dynamic.Interface
	http    *http.Client
	host    string
}

func valid(s string) bool   { return len(validation.IsDNS1123Subdomain(s)) == 0 }
func nsValid(s string) bool { return len(validation.IsDNS1123Label(s)) == 0 }
func New(c Config, kubeconfig string) (*Service, error) {
	if !c.validRelease() || c.Operations != nil && !c.Operations.validate() {
		return nil, Invalid
	}
	if !nsValid(c.Cluster) || !nsValid(c.Namespace) || c.Context == "" || kubeconfig == "" || (c.WorkflowNamespace != "" && !nsValid(c.WorkflowNamespace)) {
		return nil, Invalid
	}
	for _, a := range c.Artifacts {
		if !valid(a) {
			return nil, Invalid
		}
	}
	// Only static credentials from the explicitly selected context. No exec,
	// impersonation, external file resolution or default kubeconfig fallback.
	raw, err := os.ReadFile(kubeconfig)
	if err != nil {
		return nil, Invalid
	}
	k, err := clientcmd.Load(raw)
	if err != nil {
		return nil, Invalid
	}
	ctx := k.Contexts[c.Context]
	if ctx == nil {
		return nil, Invalid
	}
	cl, a := k.Clusters[ctx.Cluster], k.AuthInfos[ctx.AuthInfo]
	if cl == nil || a == nil || cl.InsecureSkipTLSVerify || cl.ProxyURL != "" || a.Exec != nil || a.AuthProvider != nil || a.Impersonate != "" || a.TokenFile != "" || a.Username != "" || a.Password != "" || a.ClientKey != "" || a.ClientCertificate != "" || cl.CertificateAuthority != "" {
		return nil, Invalid
	}
	u, err := url.Parse(cl.Server)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.Trim(u.Path, "/") != "" {
		return nil, Invalid
	}
	cert := len(a.ClientCertificateData) > 0 && len(a.ClientKeyData) > 0
	if (a.Token != "") == cert {
		return nil, Invalid
	}
	cfg := &rest.Config{Host: cl.Server, BearerToken: a.Token, Timeout: 8 * time.Second, UserAgent: "iacstack-mcp/" + Version,
		TLSClientConfig: rest.TLSClientConfig{CAData: cl.CertificateAuthorityData, CertData: a.ClientCertificateData, KeyData: a.ClientKeyData, ServerName: cl.TLSServerName},
		Proxy:           func(*http.Request) (*url.URL, error) { return nil, nil }, WarningHandler: rest.NoWarnings{}}
	h, err := rest.HTTPClientFor(cfg)
	if err != nil {
		return nil, Invalid
	}
	h.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	h.Transport = boundedTransport{h.Transport}
	d, err := dynamic.NewForConfigAndClient(cfg, h)
	if err != nil {
		return nil, Invalid
	}
	return &Service{Config: c, api: d, http: h, host: strings.TrimRight(cl.Server, "/")}, nil
}

type boundedTransport struct{ http.RoundTripper }
type boundedBody struct {
	io.Reader
	io.Closer
}

func (b boundedTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	res, e := b.RoundTripper.RoundTrip(r)
	if e == nil {
		res.Body = boundedBody{io.LimitReader(res.Body, 12<<20), res.Body}
		// Never ask client-go to resend a mutation on Retry-After.
		if r.Method != http.MethodGet {
			res.Header.Del("Retry-After")
		}
	}
	return res, e
}

func check(o *unstructured.Unstructured, g schema.GroupVersionResource, ns, name string) error {
	if o.GetAPIVersion() != g.GroupVersion().String() || o.GetKind() != kinds[g] {
		return Unsupported
	}
	if o.GetNamespace() != ns || o.GetName() != name || !valid(name) || !opaque(string(o.GetUID())) {
		return Conflict
	}
	return nil
}
func (s *Service) get(ctx context.Context, g schema.GroupVersionResource, name string) (Object, error) {
	if !valid(name) {
		return nil, Invalid
	}
	ns := s.Namespace
	if g == workflows || g == pods || g == pipelines || g == tasks || g == customs {
		ns = s.WorkflowNamespace
		if ns == "" {
			return nil, Unsupported
		}
	}
	o, e := s.api.Resource(g).Namespace(ns).Get(ctx, name, metav1.GetOptions{})
	if e != nil {
		return nil, classify(e)
	}
	return o.Object, check(o, g, ns, name)
}
func (s *Service) page(ctx context.Context, g schema.GroupVersionResource, opts metav1.ListOptions) ([]Object, string, error) {
	ns := s.Namespace
	if g == pods {
		ns = s.WorkflowNamespace
		if ns == "" {
			return nil, "", Unsupported
		}
	}
	list, e := s.api.Resource(g).Namespace(ns).List(ctx, opts)
	if e != nil {
		if apierrors.IsNotFound(e) {
			return nil, "", Unsupported
		}
		return nil, "", classify(e)
	}
	if list.GetAPIVersion() != g.GroupVersion().String() || list.GetKind() != kinds[g]+"List" {
		return nil, "", Unsupported
	}
	var rows []Object
	for i := range list.Items {
		o := &list.Items[i]
		if e := check(o, g, ns, o.GetName()); e != nil {
			return nil, "", e
		}
		rows = append(rows, o.Object)
	}
	return rows, list.GetContinue(), nil
}
func (s *Service) tail(ctx context.Context, name string) ([]byte, error) {
	return s.containerTail(ctx, name, "main")
}
func (s *Service) containerTail(ctx context.Context, name, container string) ([]byte, error) {
	if !nsValid(container) {
		return nil, Invalid
	}
	if !valid(name) || !nsValid(s.WorkflowNamespace) {
		return nil, Invalid
	}
	path := fmt.Sprintf("%s/api/v1/namespaces/%s/pods/%s/log?container=%s&tailLines=100&limitBytes=16384", s.host, s.WorkflowNamespace, name, container)
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, path, nil)
	if e != nil {
		return nil, Unavailable
	}
	res, e := s.http.Do(req)
	if e != nil {
		return nil, Unavailable
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 403, 401:
		return nil, Forbidden
	case 404:
		return nil, Missing
	case 200:
		return io.ReadAll(io.LimitReader(res.Body, 16384))
	default:
		return nil, Unavailable
	}
}
