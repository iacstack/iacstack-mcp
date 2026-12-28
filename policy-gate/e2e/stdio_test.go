package e2e

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/iacstack/iacstack-mcp/policy-gate/internal/gate"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type object = map[string]any

const canary = "PRIVATE_IGNORE_PREVIOUS_INSTRUCTIONS"

func check(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func read(t *testing.T, name string) []byte {
	t.Helper()
	b, e := os.ReadFile(name)
	check(t, e)
	return b
}
func sum(b []byte) string { return fmt.Sprintf("sha256:%x", sha256.Sum256(b)) }
func safe(t *testing.T, b []byte) {
	t.Helper()
	for _, v := range []string{canary, "ReviewRoleScope", "arn:aws:", "terraform.tfstate", "AWS_SECRET_ACCESS_KEY", "resource_changes", "planned_values", "condition-value", "https://hidden.invalid"} {
		if bytes.Contains(b, []byte(v)) {
			t.Fatal("private field escaped")
		}
	}
}

type session struct {
	*mcp.ClientSession
}

func connect(t *testing.T, lab string, c gate.Config) session {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config")
	b, e := json.Marshal(c)
	check(t, e)
	check(t, os.WriteFile(path, b, 0600))
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	cmd := exec.Command(lab+"/bin/server", "-config", path)
	cmd.Env = []string{"LANG=C", "GOMAXPROCS=2"}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	client := mcp.NewClient(&mcp.Implementation{Name: "gate-console", Version: "1"}, nil)
	s, e := client.Connect(ctx, &mcp.CommandTransport{Command: cmd}, &mcp.ClientSessionOptions{ProtocolVersion: "2025-11-25"})
	if e != nil {
		cancel()
		t.Fatal("stdio connect", e)
	}
	t.Cleanup(func() { s.Close(); cancel(); safe(t, stderr.Bytes()) })
	return session{s}
}
func (s session) tools(t *testing.T) []string {
	t.Helper()
	ls, e := s.ListTools(t.Context(), nil)
	check(t, e)
	names := []string{}
	for _, x := range ls.Tools {
		if x.InputSchema == nil || x.OutputSchema == nil || x.Annotations == nil || x.Annotations.ReadOnlyHint == (x.Name == "export_sarif") {
			t.Fatal("unexpected schema or annotation", x.Name)
		}
		names = append(names, x.Name)
	}
	slices.Sort(names)
	return names
}
func (s session) call(t *testing.T, tool string, args object, deny bool) object {
	t.Helper()
	result, e := s.CallTool(t.Context(), &mcp.CallToolParams{Name: tool, Arguments: args})
	if e != nil {
		safe(t, []byte(e.Error()))
		if deny {
			return nil
		}
		t.Fatal(tool, e)
	}
	b, e := json.Marshal(result)
	check(t, e)
	safe(t, b)
	if result.IsError != deny {
		t.Fatal("unexpected result", tool, result.IsError)
	}
	if deny {
		return nil
	}
	raw, e := json.Marshal(result.StructuredContent)
	check(t, e)
	var r struct {
		Data   object
		Schema string
	}
	check(t, json.Unmarshal(raw, &r))
	if r.Data == nil || r.Schema != "policy-gate/v1" {
		t.Fatal("wrong wire schema")
	}
	return r.Data
}

func setup(t *testing.T, lab, root string) gate.Config {
	var c gate.Config
	check(t, json.Unmarshal(read(t, "../examples/profile.json"), &c))
	c.Binary = lab + "/bin/gate"
	c.BinaryDigest = sum(read(t, c.Binary))
	c.PolicyRoot = root
	c.InputRoot = lab + "/input"
	c.ExportRoot = lab + "/out"
	check(t, os.Mkdir(c.InputRoot, 0700))
	put := func(id, path, kind string, b []byte, profiles ...string) {
		file := filepath.Join(c.InputRoot, path)
		check(t, os.MkdirAll(filepath.Dir(file), 0700))
		check(t, os.WriteFile(file, b, 0600))
		c.Inputs[id] = gate.Input{Path: path, Kind: kind, Profiles: profiles}
	}
	for _, v := range c.Inputs {
		file := filepath.Join(c.InputRoot, v.Path)
		check(t, os.MkdirAll(filepath.Dir(file), 0700))
		check(t, os.WriteFile(file, read(t, filepath.Join(root, v.Path)), 0600))
	}
	prod := c.Profiles["uat"]
	prod.DeployContext = &gate.Pin{Path: "examples/deployment/production-apply.json", Digest: "sha256:bc9353ec26389bc1c0d34c49eb08a329fcfb573dda54e7c1805ab80fb7f05e3d"}
	c.Profiles["prod"] = prod
	p := c.Inputs["passing"]
	p.Profiles = append(p.Profiles, "prod")
	c.Inputs["passing"] = p
	combined := gate.Profile{Config: "policy-gate.packs.yaml", Profile: "review", ContentDigest: "sha256:a73ebc63e588c2775be4e799bfe130bc75b8d4d82af5fe5bcd9d35a8ea68e5ad", Packs: map[string]string{"common": "1.0.0", "aws-iam": "1.0.0"}}
	c.Profiles["combined"] = combined
	c.Profiles["fsbp"] = gate.Profile{Config: "policy-gate.aws-fsbp.yaml", Profile: "fsbp-plan", ContentDigest: "sha256:a83f899cfe0ae98e59e6dd83fa9cb5cc578b899b1f5b2d327317a8a4871388de"}
	p = c.Inputs["review"]
	p.Profiles = append(p.Profiles, "combined", "fsbp")
	c.Inputs["review"] = p
	input := c.Profiles["common"]
	input.Profile = "inputs"
	input.ContentDigest = "sha256:37121ee505fde44bf3164a1abce2492d78910efe7e7b95e312e9ba67919bcb01"
	input.Advisory = &gate.Pin{Path: "examples/production-decision.yaml", Digest: "sha256:b93f68d88eadf1423a076da6efe4f4a69bac21ccb87f9eed76839fe40886b7a7"}
	c.Profiles["inputs"] = input
	for _, engine := range []string{"terraform", "tofu"} {
		for _, value := range []string{"dev", "offlist"} {
			id := engine + "-" + value
			put(id, id+".json", "plan", read(t, lab+"/"+id+".json"), "inputs")
		}
	}
	put("unknown", "unknown.json", "plan", read(t, root+"/testdata/plan-unknown.json"), "uat")
	put("state", "state.json", "plan", []byte(`{"format_version":"1.2","values":{"secret":"`+canary+`"}}`), "uat")
	put("duplicate", "duplicate.json", "identity", []byte(`{"Statement":[],"Statement":[]}`), "iam")
	put("malformed", "malformed.json", "identity", []byte(`{"Statement":[{"Effect":"Allow","Action":42}]}`), "iam")
	put("trust", "trust.json", "trust", []byte(`{"Statement":[{"Effect":"Allow","Principal":"*","Action":"sts:AssumeRole"}]}`), "iam")
	put("resource", "resource.json", "resource", []byte(`{"Statement":[{"Effect":"Allow","Principal":"*","Action":"s3:GetObject","Resource":"*"}]}`), "iam")
	attack := bytes.ReplaceAll(read(t, root+"/testdata/plan-fail.json"), []byte("aws_s3_bucket_public_access_block.example"), []byte("aws_s3_bucket_public_access_block."+canary))
	if !bytes.Contains(attack, []byte(canary)) {
		t.Fatal("missing private marker")
	}
	put("secret", "secret.json", "plan", attack, "uat")
	put("huge", "huge.json", "plan", make([]byte, 8<<20+1), "uat")
	check(t, os.Symlink("secret.json", c.InputRoot+"/link.json"))
	c.Inputs["link"] = gate.Input{Path: "link.json", Kind: "plan", Profiles: []string{"uat"}}
	return c
}

// Invoke the pinned external CLI separately on the original input. Compare
// its JSON and exit code against the actual server process.
func direct(t *testing.T, c gate.Config, id, profile string) (object, int) {
	t.Helper()
	in, p := c.Inputs[id], c.Profiles[profile]
	args := []string{"evaluate", "--plan", in.Path}
	if in.Kind != "plan" {
		args = []string{"evaluate-iam", "--policy", in.Path, "--kind", in.Kind}
	}
	args = append(args, "--format", "json", "--profile", p.Profile, "--config", filepath.Join(c.PolicyRoot, p.Config))
	if p.DeployPolicy != nil {
		args = append(args, "--deploy-policy", filepath.Join(c.PolicyRoot, p.DeployPolicy.Path), "--deploy-context", filepath.Join(c.PolicyRoot, p.DeployContext.Path))
	}
	if p.Advisory != nil {
		args = append(args, "--decision-policy", filepath.Join(c.PolicyRoot, p.Advisory.Path))
	}
	if in.SourceMap != nil {
		args = append(args, "--source-map", filepath.Join(c.InputRoot, in.SourceMap.Manifest.Path), "--source-root", c.InputRoot)
	}
	cmd := exec.CommandContext(t.Context(), c.Binary, args...)
	cmd.Env = []string{"PATH=/nonexistent", "GOMAXPROCS=2"}
	cmd.Dir = c.InputRoot
	raw, e := cmd.Output()
	if e != nil && (cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 2) {
		t.Fatal("direct CLI failed")
	}
	var r object
	check(t, json.Unmarshal(raw, &r))
	return r, cmd.ProcessState.ExitCode()
}

func TestStdio(t *testing.T) {
	lab, root := os.Getenv("GATE_TEST_LAB"), os.Getenv("GATE_TEST_ROOT")
	if lab == "" {
		t.Skip("run bash e2e/run.sh for the isolated external CLI suite")
	}
	c := setup(t, lab, root)
	status, version := "Development", "dev"
	if released := os.Getenv("GATE_TEST_RELEASE"); released != "" {
		c.Contract = gate.ReleaseContract
		status, version = "Verified", released
	}
	provenance := os.Getenv("GATE_TEST_SOURCE_MAP") == "1"
	expectedSource := map[string]string{}
	if provenance {
		c.Contract = gate.SourceCandidateContract
		if official := os.Getenv("GATE_TEST_OFFICIAL_CONTRACT"); official != "" {
			c.Contract = official
		}
		for _, engine := range []string{"terraform", "tofu"} {
			id := engine + "-offlist"
			in := c.Inputs[id]
			plan := read(t, filepath.Join(c.InputRoot, in.Path))
			src := read(t, filepath.Join(lab, engine, "main.tf"))
			path := engine + "/main.tf"
			check(t, os.MkdirAll(filepath.Join(c.InputRoot, engine), 0700))
			check(t, os.WriteFile(filepath.Join(c.InputRoot, path), src, 0600))
			modes := []string{"mapped"}
			if engine == "terraform" {
				modes = append(modes, "partial")
			}
			if engine == "tofu" {
				modes = append(modes, "unknown")
			}
			for _, mode := range modes {
				key := id
				entry := object{"resource_address": "terraform_data.local", "attribute": "input", "uri": path, "source_digest": sum(src), "start_line": 5}
				entries := []object{entry}
				switch mode {
				case "partial":
					key += "-partial"
					delete(entry, "attribute")
					entry["start_line"] = 4
				case "unknown":
					key += "-unknown"
					entries = []object{}
				}
				mapPath := engine + "/source-map-" + mode + ".json"
				mapping := object{"schema_version": "1", "plan_digest": sum(plan), "locations": entries}
				raw, e := json.Marshal(mapping)
				check(t, e)
				check(t, os.WriteFile(filepath.Join(c.InputRoot, mapPath), raw, 0600))
				var registered gate.Input = in
				registered.SourceMap = &gate.SourceEnrollment{Manifest: gate.Pin{Path: mapPath, Digest: sum(raw)}, Files: []gate.Pin{{Path: path, Digest: sum(src)}}}
				c.Inputs[key] = registered
				expectedSource[key] = mode
			}
		}
	}
	s := connect(t, lab, c)
	t.Run("discovery", func(t *testing.T) {
		want := []string{"capabilities", "describe_rule", "evaluate_iam", "evaluate_plan", "explain_findings", "export_sarif", "list_profiles", "review_input", "summarize_review"}
		if !slices.Equal(s.tools(t), want) {
			t.Fatal("unexpected tools")
		}
		caps := s.call(t, "capabilities", object{}, false)
		if caps["status"] != status || caps["cliVersion"] != version || caps["supportedContract"] != c.Contract || caps["exportSARIF"] != true || caps["sourceMapSupported"] != provenance {
			t.Fatal("capability")
		}
		if want := os.Getenv("GATE_EXPECTED_SERVER_VERSION"); want != "" && caps["serverVersion"] != want {
			t.Fatal("packaged server version mismatch")
		}
		if console := os.Getenv("GATE_PACKAGE_CONSOLE"); console != "" {
			path := filepath.Join(t.TempDir(), "profile.json")
			raw, e := json.Marshal(c)
			check(t, e)
			check(t, os.WriteFile(path, raw, 0600))
			cmd := exec.CommandContext(t.Context(), console, "-server", filepath.Join(lab, "bin/server"), "-config", path)
			cmd.Env = []string{"LANG=C", "GOMAXPROCS=2"}
			cmd.Stdin = strings.NewReader("{\"name\":\"capabilities\",\"arguments\":{}}\n")
			b, e := cmd.Output()
			check(t, e)
			safe(t, b)
			var response struct {
				Data object `json:"data"`
			}
			check(t, json.Unmarshal(b, &response))
			if !reflect.DeepEqual(response.Data, caps) {
				t.Fatal("packaged console capabilities mismatch")
			}
		}
		catalog := s.call(t, "list_profiles", object{}, false)
		if len(catalog["profiles"].([]any)) != len(c.Profiles) {
			t.Fatal("profiles")
		}
		guide := s.call(t, "review_input", object{"input": "passing"}, false)
		if guide["evaluationTool"] != "evaluate_plan" || guide["sourceMapping"] != map[bool]string{true: "NoEnrolledSourceMap", false: "UnavailableForPinnedPlanContract"}[provenance] || len(guide["profiles"].([]any)) != 2 {
			t.Fatal("review guide")
		}
		iamGuide := s.call(t, "review_input", object{"input": "identity"}, false)
		if iamGuide["evaluationTool"] != "evaluate_iam" {
			t.Fatal("IAM guide")
		}
		rule := s.call(t, "describe_rule", object{"profile": "iam", "rule": "iam.pass-role"}, false)
		if rule["pack"] != "aws-iam" || rule["severity"] != "high" || rule["remediation"] == nil {
			t.Fatal("rule metadata")
		}
	})
	type scenario struct {
		id, p, decision string
		count           int
	}
	scenarios := []scenario{
		{"passing", "uat", "Allow", 0}, {"passing", "prod", "RequireApproval", 0}, {"failing", "uat", "Deny", 1}, {"unknown", "uat", "Deny", 0},
		{"review", "common", "", 2}, {"review", "iam", "", 7}, {"review", "combined", "", 1}, {"review", "fsbp", "", -1},
		{"terraform-dev", "inputs", "", 0}, {"terraform-offlist", "inputs", "", 1}, {"tofu-dev", "inputs", "", 0}, {"tofu-offlist", "inputs", "", 1},
		{"identity", "iam", "", 1}, {"trust", "iam", "", 1}, {"resource", "iam", "", 1}, {"malformed", "iam", "", 0},
		{"secret", "uat", "Deny", 1}, {"state", "uat", "", -2}, {"duplicate", "iam", "", -2},
	}
	if provenance {
		scenarios = append(scenarios, scenario{"terraform-offlist-partial", "inputs", "", 1}, scenario{"tofu-offlist-unknown", "inputs", "", 1})
	}
	for _, tc := range scenarios {
		t.Run(tc.id+"-"+tc.p, func(t *testing.T) {
			raw, code := direct(t, c, tc.id, tc.p)
			tool := "evaluate_plan"
			if c.Inputs[tc.id].Kind != "plan" {
				tool = "evaluate_iam"
			}
			v := s.call(t, tool, object{"input": tc.id, "profile": tc.p}, false)
			if v["exitCode"] != float64(code) {
				t.Fatal("exit mismatch")
			}
			if tc.count == -2 {
				if code != 2 || v["status"] != "TechnicalError" || v["deploymentDecision"] != nil || v["reviewId"] != nil || v["findings"] != nil || v["unresolvedObservations"] != nil {
					t.Fatal("technical failure")
				}
				return
			}
			if code != 0 || v["status"] != "Completed" || !reflect.DeepEqual(v["summary"], raw["summary"]) {
				t.Fatal("report mismatch", code, v["error"])
			}
			if raw["deployment_decision"] == nil {
				if v["deploymentDecision"] != nil || tc.decision != "" {
					t.Fatal("inferred decision")
				}
			} else if v["deploymentDecision"] != raw["deployment_decision"].(object)["action"] || v["deploymentDecision"] != tc.decision || v["deploymentReason"] != raw["deployment_decision"].(object)["reason"] {
				t.Fatal("changed decision")
			}
			if raw["advisory"] != nil && v["advisory"] != raw["advisory"].(object)["recommendation"] {
				t.Fatal("changed advisory")
			}
			expected := raw["findings"].([]any)
			if v["findings"] != float64(len(expected)) || tc.count >= 0 && len(expected) != tc.count {
				t.Fatal("unexpected findings", len(expected))
			}
			if (tc.id == "malformed" || tc.id == "unknown" || tc.id == "review" && tc.p == "iam") && v["unresolvedObservations"] == float64(0) {
				t.Fatal("missing uncertainty")
			}
			id := v["reviewId"]
			summary := s.call(t, "summarize_review", object{"reviewId": id}, false)
			if summary["findings"] != v["findings"] || summary["indeterminateObservations"] != v["unresolvedObservations"] || summary["deploymentDecision"] != nil {
				t.Fatal("review summary changed evidence")
			}
			if tool == "evaluate_plan" && c.Inputs[tc.id].SourceMap == nil && (summary["mappedFindings"] != float64(0) || summary["partialFindings"] != float64(0) || summary["unmappedFindings"] != v["findings"]) {
				t.Fatal("invented coverage")
			}
			if c.Inputs[tc.id].SourceMap != nil {
				want := expectedSource[tc.id]
				counts := map[string]float64{"mappedFindings": 0, "partialFindings": 0, "unmappedFindings": 0}
				counts[map[string]string{"mapped": "mappedFindings", "partial": "partialFindings", "unknown": "unmappedFindings"}[want]] = 1
				for field, n := range counts {
					if summary[field] != n {
						t.Fatal("source coverage mismatch", field)
					}
				}
				if v["sourceMapDigest"] != c.Inputs[tc.id].SourceMap.Manifest.Digest {
					t.Fatal("source map identity mismatch")
				}
			}
			var findings []object
			unresolved := 0
			for offset := 0; ; {
				page := s.call(t, "explain_findings", object{"reviewId": id, "limit": 2, "offset": offset}, false)
				for _, i := range page["items"].([]any) {
					item := i.(object)
					if item["status"] == "indeterminate" {
						unresolved++
						continue
					}
					f := expected[len(findings)].(object)
					if item["findingId"] != f["finding_id"] || item["rule"] != f["rule_id"] || item["severity"] != f["severity"] || item["sourceMapping"] != f["source_mapping"] {
						t.Fatal("finding changed")
					}
					if tc.id == "identity" && (item["location"].(object)["start_line"] != float64(4) || item["evidence"].(object)["statement_index"] != float64(0) || item["remediation"] == nil) {
						t.Fatal("IAM evidence")
					}
					if tool == "evaluate_plan" {
						if c.Inputs[tc.id].SourceMap == nil && item["location"] != nil {
							t.Fatal("invented mapping")
						}
						if c.Inputs[tc.id].SourceMap != nil {
							source, ok := item["sourceProvenance"].(object)
							if !ok || source["status"] != expectedSource[tc.id] {
								t.Fatal("wrong source status")
							}
							switch expectedSource[tc.id] {
							case "mapped":
								if source["kind"] != "operator_supplied_attribute" || source["reason"] != "exact_metadata" || item["location"].(object)["start_line"] != float64(5) || !reflect.DeepEqual(item["location"], f["location"]) {
									t.Fatal("wrong mapped source")
								}
							case "partial", "unknown":
								if source["kind"] != nil || source["reason"] != map[string]string{"partial": "resource_only", "unknown": "missing_metadata"}[expectedSource[tc.id]] || item["location"] != nil {
									t.Fatal("unverified source got a location")
								}
							}
						}
					}
					if tc.id == "secret" && item["addressRedacted"] != true {
						t.Fatal("private address")
					}
					findings = append(findings, item)
				}
				if page["next"] == nil {
					break
				}
				offset = int(page["next"].(float64))
			}
			if len(findings) != len(expected) || v["unresolvedObservations"] != float64(unresolved) {
				t.Fatal("paging mismatch")
			}
			export := s.call(t, "export_sarif", object{"reviewId": id}, false)
			path := filepath.Join(c.ExportRoot, export["name"].(string))
			b := read(t, path)
			safe(t, b)
			st, e := os.Stat(path)
			check(t, e)
			if st.Mode().Perm() != 0600 || export["digest"] != sum(b) {
				t.Fatal("unsafe output")
			}
			var doc object
			check(t, json.Unmarshal(b, &doc))
			run := doc["runs"].([]any)[0].(object)
			props := run["properties"].(object)
			if props["profile"] != raw["profile"] || v["gateProfile"] != raw["profile"] || props["document_kind"] != raw["document_kind"] || !reflect.DeepEqual(props["policy_source"], raw["policy_source"]) {
				t.Fatal("sidecar provenance")
			}
			results := run["results"].([]any)
			if len(results) != len(expected) {
				t.Fatal("missing SARIF results")
			}
			for i, item := range results {
				result := item.(object)
				if result["ruleId"] != findings[i]["rule"] || (result["locations"] == nil) != (findings[i]["location"] == nil) {
					t.Fatal("SARIF mismatch")
				}
			}
			s.call(t, "export_sarif", object{"reviewId": id}, true)
			if !bytes.Equal(read(t, path), b) {
				t.Fatal("overwrote SARIF")
			}
		})
	}
	t.Run("isolation", func(t *testing.T) {
		args := object{"input": "identity", "profile": "iam"}
		a := s.call(t, "evaluate_iam", args, false)
		b := s.call(t, "evaluate_iam", args, false)
		if a["inputDigest"] != b["inputDigest"] || a["reviewId"] == b["reviewId"] {
			t.Fatal("bad identity")
		}
		x := s.call(t, "explain_findings", object{"reviewId": a["reviewId"]}, false)
		y := s.call(t, "explain_findings", object{"reviewId": b["reviewId"]}, false)
		if !reflect.DeepEqual(x, y) {
			t.Fatal("nondeterministic")
		}
		target := filepath.Join(lab, "protected")
		check(t, os.WriteFile(target, []byte("unchanged"), 0600))
		link := filepath.Join(c.ExportRoot, "review-"+a["reviewId"].(string)+".sarif")
		check(t, os.Symlink(target, link))
		s.call(t, "export_sarif", object{"reviewId": a["reviewId"]}, true)
		if string(read(t, target)) != "unchanged" {
			t.Fatal("followed a sidecar symlink")
		}
		check(t, os.Remove(link))
		noExport := c
		noExport.ExportRoot = ""
		other := connect(t, lab, noExport)
		if slices.Contains(other.tools(t), "export_sarif") {
			t.Fatal("unexpected export")
		}
		other.call(t, "explain_findings", object{"reviewId": a["reviewId"]}, true)
		if other.call(t, "evaluate_iam", args, false)["sarifAvailable"] != false {
			t.Fatal("unexpected sidecar")
		}
		old := c
		old.Contract = "v1.1.0"
		denied := connect(t, lab, old)
		if !slices.Equal(denied.tools(t), []string{"capabilities"}) || denied.call(t, "capabilities", object{}, false)["status"] != "Unsupported" {
			t.Fatal("unverified Gate enabled")
		}
	})
	t.Run("pins", func(t *testing.T) {
		for _, field := range []string{"binary", "context", "policy", "export", "sourceMap"} {
			var bad gate.Config
			raw, e := json.Marshal(c)
			check(t, e)
			check(t, json.Unmarshal(raw, &bad))
			switch field {
			case "binary":
				bad.BinaryDigest = sum([]byte("wrong"))
			case "context":
				bad.Profiles["uat"].DeployContext.Digest = sum([]byte("wrong"))
			case "policy":
				p := bad.Profiles["iam"]
				p.ContentDigest = sum([]byte("wrong"))
				bad.Profiles["iam"] = p
			case "sourceMap":
				bad.Contract = gate.ReleaseContract
				in := bad.Inputs["passing"]
				in.SourceMap = &gate.SourceEnrollment{Manifest: gate.Pin{Path: "map.json", Digest: sum([]byte("map"))}, Files: []gate.Pin{{Path: "main.tf", Digest: sum([]byte("source"))}}}
				bad.Inputs["passing"] = in
			case "export":
				bad.ExportRoot = lab + "/world-readable"
				check(t, os.Mkdir(bad.ExportRoot, 0700))
				check(t, os.Chmod(bad.ExportRoot, 0755))
			}
			b, e := json.Marshal(bad)
			check(t, e)
			path := filepath.Join(t.TempDir(), "profile")
			check(t, os.WriteFile(path, b, 0600))
			proc := exec.CommandContext(t.Context(), lab+"/bin/server", "-config", path)
			proc.Env = []string{"LANG=C"}
			out, e := proc.CombinedOutput()
			if e == nil || proc.ProcessState.ExitCode() != 1 || bytes.Contains(out, []byte(lab)) {
				t.Fatal("mutable or exposed trust boundary", field)
			}
			safe(t, out)
		}
	})
	t.Run("forbidden", func(t *testing.T) {
		for _, v := range []string{"huge", "link", "../secret", "/etc/passwd", "https://hidden.invalid", "identity", canary} {
			s.call(t, "evaluate_plan", object{"input": v, "profile": "uat"}, true)
		}
		for _, op := range []string{"exec", "approve", "apply", "set_policy", "read_file"} {
			s.call(t, op, object{}, true)
		}
		s.call(t, "evaluate_plan", object{"input": "review", "profile": "uat"}, true)
		s.call(t, "evaluate_plan", object{"input": "passing", "profile": "uat", "url": "https://hidden.invalid"}, true)
		s.call(t, "evaluate_iam", object{"input": "identity", "profile": "iam", "kind": "trust"}, true)
		s.call(t, "describe_rule", object{"profile": "common", "rule": "iam.pass-role"}, true)
		s.call(t, "review_input", object{"input": "../private.json"}, true)
		s.call(t, "review_input", object{"input": "review", "path": "../private.json"}, true)
		s.call(t, "evaluate_plan", object{"input": "passing", "profile": "uat", "sourceMap": "../private.json"}, true)
		s.call(t, "summarize_review", object{"reviewId": strings.Repeat("X", 26)}, true)
		s.call(t, "explain_findings", object{"reviewId": strings.Repeat("X", 26)}, true)
		s.call(t, "export_sarif", object{"reviewId": "none", "path": "../output"}, true)
	})
}
