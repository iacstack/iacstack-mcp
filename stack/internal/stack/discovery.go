package stack

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// Discovery describes served resources and verbs only. It neither grants
// permission nor establishes the controller/runner version or readiness.
func (s *Service) discovery(ctx context.Context) (map[string]string, error) {
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, s.host+"/apis/"+contract, nil)
	if e != nil {
		return nil, Unavailable
	}
	res, e := s.http.Do(req)
	if e != nil {
		return nil, Unavailable
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case 401, 403:
		return nil, Forbidden
	case 404:
		return nil, Unsupported
	case 200:
	default:
		return nil, Unavailable
	}
	var list metav1.APIResourceList
	if json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&list) != nil {
		return nil, Unavailable
	}
	if list.GroupVersion != contract {
		return nil, Unsupported
	}
	out := map[string]string{}
	for g, verb := range map[schema.GroupVersionResource]string{stacks: "get", runs: "create", slots: "patch", retries: "create", checks: "create"} {
		out[g.Resource] = string(Unsupported)
		for _, r := range list.APIResources {
			if r.Name == g.Resource && r.Kind == kinds[g] && r.Namespaced && slices.Contains(r.Verbs, "get") && slices.Contains(r.Verbs, verb) {
				out[g.Resource] = "Served"
				break
			}
		}
	}
	return out, nil
}
