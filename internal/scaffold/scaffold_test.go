package scaffold

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/subzone/devops-assistant/internal/validate"
)

func files(r *Result) map[string]string {
	m := map[string]string{}
	for _, f := range r.Files {
		m[f.Path] = f.Content
	}
	return m
}

func clean(t *testing.T, r *Result) {
	t.Helper()
	for _, f := range r.Files {
		for _, bad := range []string{"[[", "]]", "<no value>", ":latest", "REPLACE_WITH_GITOPS_REPO_URL"} {
			if bad == "REPLACE_WITH_GITOPS_REPO_URL" && r.Params.RepoURL == "" {
				continue
			}
			if strings.Contains(f.Content, bad) {
				t.Errorf("%s contains %q", f.Path, bad)
			}
		}
		if strings.Contains(f.Content, "\t") {
			t.Errorf("%s contains a tab", f.Path)
		}
	}
}

func TestServiceDefaults(t *testing.T) {
	r, err := Render("service", Params{Name: "api", Image: "ghcr.io/acme/api"}, "")
	if err != nil {
		t.Fatal(err)
	}
	clean(t, r)
	m := files(r)
	if len(m) != 15 {
		t.Fatalf("want 15 files, got %d: %v", len(m), keys(m))
	}
	for _, want := range []string{"apps/api/base/deployment.yaml", "apps/api/overlays/prod/kustomization.yaml", "clusters/dev/api.yaml", "docs/runbooks/api.md", "apps/api/catalog-info.yaml"} {
		if _, ok := m[want]; !ok {
			t.Errorf("missing %s", want)
		}
	}
	for _, absent := range []string{"apps/api/base/externalsecret.yaml", "apps/api/base/httproute.yaml", "apps/api/base/servicemonitor.yaml"} {
		if _, ok := m[absent]; ok {
			t.Errorf("%s should only be generated when asked for", absent)
		}
	}
	if !strings.Contains(m["apps/api/overlays/prod/kustomization.yaml"], "value: 3") || !strings.Contains(m["apps/api/overlays/dev/kustomization.yaml"], "value: 1") {
		t.Error("replica ranges per env are wrong")
	}
	if !strings.Contains(m["clusters/prod/api.yaml"], "prune: false") {
		t.Error("prune must stay off")
	}
	d := m["apps/api/base/deployment.yaml"]
	for _, want := range []string{"runAsNonRoot: true", "readOnlyRootFilesystem: true", "allowPrivilegeEscalation: false", "limits:", "readinessProbe", "drop: [\"ALL\"]"} {
		if !strings.Contains(d, want) {
			t.Errorf("deployment lacks %s", want)
		}
	}
	if len(r.Validate) != 3 {
		t.Errorf("validate = %v", r.Validate)
	}
}

func TestServiceFull(t *testing.T) {
	r, err := Render("service", Params{
		Name: "api", Image: "ghcr.io/acme/api", Tag: "1.2.3", Envs: []string{"dev", "prod"},
		RepoURL: "https://github.com/acme/gitops.git", Clusters: map[string]string{"prod": "prod-eu"},
		Metrics: true, Host: "api.acme.dev", Gateway: "gateway-system/public", SecretStore: "vault", Team: "@acme/payments",
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	clean(t, r)
	m := files(r)
	if !strings.Contains(m["apps/api/overlays/dev/kustomization.yaml"], "value: dev.api.acme.dev") {
		t.Error("dev should get its own hostname")
	}
	if strings.Contains(m["apps/api/overlays/prod/kustomization.yaml"], "HTTPRoute") {
		t.Error("prod keeps the base hostname")
	}
	if !strings.Contains(m["clusters/prod/api.yaml"], "name: prod-eu") || !strings.Contains(m["clusters/dev/api.yaml"], "name: in-cluster") {
		t.Error("cluster mapping not applied")
	}
	if !strings.Contains(m["apps/api/base/prometheusrule.yaml"], "runbook_url: https://github.com/acme/gitops/blob/main/docs/runbooks/api.md#crashloop") {
		t.Error("runbook_url missing")
	}
	if !strings.Contains(m["apps/api/base/prometheusrule.yaml"], "{{ $labels.pod }}") {
		t.Error("Prometheus template variables must survive rendering")
	}
	if !strings.Contains(m["apps/api/base/externalsecret.yaml"], "key: api/api") || strings.Contains(m["apps/api/base/externalsecret.yaml"], "kind: Secret\n") {
		t.Error("ExternalSecret wrong")
	}
	np := m["apps/api/base/networkpolicy.yaml"]
	if !strings.Contains(np, "kubernetes.io/metadata.name: gateway-system") || !strings.Contains(np, "kubernetes.io/metadata.name: monitoring") {
		t.Error("NetworkPolicy should admit the gateway and Prometheus")
	}
	if !strings.Contains(m["apps/api/catalog-info.yaml"], "owner: payments") {
		t.Error("catalog owner")
	}
	if !strings.Contains(m["apps/api/base/kustomization.yaml"], "- dashboard.yaml") {
		t.Error("base must list the optional resources")
	}
}

func TestNormalizeRejects(t *testing.T) {
	cases := map[string]Params{
		"traversal":     {Name: "../etc", Image: "ghcr.io/a/b"},
		"tagged image":  {Name: "api", Image: "ghcr.io/a/b:1.0"},
		"digest image":  {Name: "api", Image: "ghcr.io/a/b@sha256:abc"},
		"latest":        {Name: "api", Image: "ghcr.io/a/b", Tag: "latest"},
		"host no gw":    {Name: "api", Image: "ghcr.io/a/b", Host: "api.acme.dev"},
		"unknown env":   {Name: "api", Image: "ghcr.io/a/b", Clusters: map[string]string{"qa": "x"}},
		"apps dir up":   {Name: "api", Image: "ghcr.io/a/b", AppsDir: "../apps"},
		"apps dir abs":  {Name: "api", Image: "ghcr.io/a/b", AppsDir: "/etc"},
		"yaml in key":   {Name: "api", Image: "ghcr.io/a/b", SecretStore: "vault", SecretKey: "a\nb: c"},
		"repo url":      {Name: "api", Image: "ghcr.io/a/b", RepoURL: "https://x\n  evil: 1"},
		"health":        {Name: "api", Image: "ghcr.io/a/b", Health: "healthz"},
		"no image":      {Name: "api"},
		"duplicate env": {Name: "api", Image: "ghcr.io/a/b", Envs: []string{"dev", "dev"}},
	}
	for name, p := range cases {
		if _, err := Normalize("service", p); err == nil {
			t.Errorf("%s: accepted %+v", name, p)
		}
	}
	if _, err := Normalize("nope", Params{}); err == nil {
		t.Error("unknown kind accepted")
	}
	if _, err := Normalize("service", Params{Name: "api", Image: "registry.local:5000/team/api"}); err != nil {
		t.Errorf("registry with port rejected: %v", err)
	}
}

func TestWriteNeverOverwrites(t *testing.T) {
	dir := t.TempDir()
	keep := filepath.Join(dir, "apps/api/base/deployment.yaml")
	os.MkdirAll(filepath.Dir(keep), 0o755)
	os.WriteFile(keep, []byte("mine\n"), 0o644)
	r, err := Render("service", Params{Name: "api", Image: "ghcr.io/acme/api"}, dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := Write(dir, ".", r); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(keep); string(b) != "mine\n" {
		t.Fatal("existing file was overwritten")
	}
	if len(r.Skipped) != 1 || r.Skipped[0] != "apps/api/base/deployment.yaml" || len(r.Written) != 14 {
		t.Fatalf("written=%d skipped=%v", len(r.Written), r.Skipped)
	}
}

func TestInside(t *testing.T) {
	base := t.TempDir()
	for _, bad := range []string{"..", "../x", "/", filepath.Dir(base)} {
		if _, err := Inside(base, bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	link := filepath.Join(base, "out")
	os.Symlink(os.TempDir(), link)
	if _, err := Inside(base, "out"); err == nil {
		t.Error("symlink out of the working directory accepted")
	}
	if _, err := Inside(base, "sub/dir"); err != nil {
		t.Error(err)
	}
}

func TestCIAndPromote(t *testing.T) {
	r, err := Render("ci", Params{Name: "api", Image: "ghcr.io/acme/api", GitOpsRepo: "acme/gitops", BuildDir: "services/api"}, "")
	if err != nil {
		t.Fatal(err)
	}
	clean(t, r)
	b := r.Files[0].Content
	for _, want := range []string{"actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1", "exit-code: \"1\"", "cosign sign --yes", "id-token: write", "repository: acme/gitops", "steps.app-token.outputs.token", "overlays/dev/kustomization.yaml", "\"services/api/**\"", "registry: ghcr.io"} {
		if !strings.Contains(b, want) {
			t.Errorf("build workflow lacks %s", want)
		}
	}
	r, _ = Render("ci", Params{Name: "api", Image: "123456789012.dkr.ecr.eu-west-1.amazonaws.com/api"}, "")
	if b := r.Files[0].Content; !strings.Contains(b, "registry: 123456789012.dkr.ecr.eu-west-1.amazonaws.com") || strings.Contains(b, "app-token") || !strings.Contains(b, "github.token") {
		t.Error("non-ghcr registry or same-repo pin wrong")
	}
	r, err = Render("promote", Params{Name: "api", Image: "ghcr.io/acme/api"}, "")
	if err != nil {
		t.Fatal(err)
	}
	clean(t, r)
	p := r.Files[0].Content
	from := p[strings.Index(p, "from:"):strings.Index(p, "to:")]
	if !strings.Contains(from, "- dev") || !strings.Contains(from, "- staging") || strings.Contains(from, "- prod") {
		t.Errorf("from options wrong:\n%s", from)
	}
	to := p[strings.Index(p, "to:"):strings.Index(p, "permissions:")]
	if strings.Contains(to, "- dev") || !strings.Contains(to, "- prod") {
		t.Errorf("to options wrong:\n%s", to)
	}
	if strings.Contains(p, "${{ inputs.from }}\"") || strings.Contains(p, "run: ${{") {
		t.Error("inputs must reach the script through env")
	}
}

func TestRepo(t *testing.T) {
	Version = "9.9.9"
	r, err := Render("repo", Params{Team: "acme/platform"}, "")
	if err != nil {
		t.Fatal(err)
	}
	clean(t, r)
	m := files(r)
	if !strings.Contains(m[".github/CODEOWNERS"], "@acme/platform") {
		t.Error("CODEOWNERS team")
	}
	if !strings.Contains(m[".github/workflows/validate.yml"], "releases/download/v9.9.9") || !strings.Contains(m[".github/workflows/validate.yml"], "sha256sum -c") {
		t.Error("validate workflow must pin and verify k8sh")
	}
	if !strings.Contains(m["renovate.json"], `"/^clusters/.+\\.ya?ml$/"`) {
		t.Error("renovate argocd pattern")
	}
}

func TestEveryTemplateIsUsed(t *testing.T) {
	used := map[string]bool{}
	for _, k := range Kinds {
		for _, f := range k.files {
			used[f.tmpl] = true
		}
	}
	for _, n := range TemplateNames() {
		if !used[n] {
			t.Errorf("template %s is not used by any kind", n)
		}
	}
}

// TestServiceBuildsAndValidates renders every overlay with kustomize and runs
// the validation pipeline on it, when kubectl or kustomize is installed.
func TestServiceBuildsAndValidates(t *testing.T) {
	_, e1 := exec.LookPath("kustomize")
	_, e2 := exec.LookPath("kubectl")
	if e1 != nil && e2 != nil {
		t.Skip("kustomize/kubectl not installed")
	}
	dir := t.TempDir()
	r, err := Render("service", Params{Name: "api", Image: "ghcr.io/acme/api", Metrics: true, SecretStore: "vault", Host: "api.acme.dev", Gateway: "gw/public", RepoURL: "https://github.com/acme/gitops"}, dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := Write(dir, ".", r); err != nil {
		t.Fatal(err)
	}
	for _, o := range r.Validate {
		rep, err := validate.Run(context.Background(), filepath.Join(dir, o), validate.Options{})
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range rep.Stages {
			if s.Status == validate.Fail {
				t.Errorf("%s: stage %s failed:\n%s", o, s.Name, s.Output)
			}
		}
		for _, s := range rep.Stages {
			t.Logf("%s: %s %s", o, s.Name, s.Status)
		}
		out, _, err := validate.Render(context.Background(), filepath.Join(dir, o), t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(out)
		for _, want := range []string{"namespace: api", "environment: ", "kind: HTTPRoute", "kind: ExternalSecret", "image: ghcr.io/acme/api:0.1.0"} {
			if !strings.Contains(string(b), want) {
				t.Errorf("%s: rendered output lacks %q", o, want)
			}
		}
	}
}

func keys(m map[string]string) []string {
	var k []string
	for x := range m {
		k = append(k, x)
	}
	return k
}
