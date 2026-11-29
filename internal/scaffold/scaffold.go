// Package scaffold renders the golden-path templates: a new service (Kustomize
// base and overlays, Argo CD Applications, alerts, dashboard, runbook,
// catalog entry), its CI pipeline, image promotion between environments, and
// repo hygiene. Rendering is deterministic: the same parameters give the same
// files, so Claude picks the parameters and the templates decide the shape.
// Writing never overwrites a file; existing files are reported as skipped.
package scaffold

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"text/template"
)

//go:embed templates
var templatesFS embed.FS

// Params are the inputs of every kind; each kind uses the ones it needs.
type Params struct {
	Name         string            `json:"name"`
	Namespace    string            `json:"namespace,omitempty"`
	Image        string            `json:"image,omitempty"`
	Tag          string            `json:"tag,omitempty"`
	Port         int               `json:"port,omitempty"`
	Envs         []string          `json:"envs,omitempty"`
	RepoURL      string            `json:"repo_url,omitempty"`
	Project      string            `json:"project,omitempty"`
	Clusters     map[string]string `json:"clusters,omitempty"`
	Health       string            `json:"health,omitempty"`
	Metrics      bool              `json:"metrics,omitempty"`
	MetricsPath  string            `json:"metrics_path,omitempty"`
	MonitoringNS string            `json:"monitoring_namespace,omitempty"`
	Host         string            `json:"host,omitempty"`
	Gateway      string            `json:"gateway,omitempty"`
	SecretStore  string            `json:"secret_store,omitempty"`
	SecretKey    string            `json:"secret_key,omitempty"`
	Team         string            `json:"team,omitempty"`
	AppsDir      string            `json:"apps_dir,omitempty"`
	ClustersDir  string            `json:"clusters_dir,omitempty"`
	GitOpsRepo   string            `json:"gitops_repo,omitempty"`
	BuildDir     string            `json:"build_dir,omitempty"`
	K8shVersion  string            `json:"-"`
}

// Kind is one template set.
type Kind struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Needs    []string `json:"needs"`
	Optional []string `json:"optional"`
	files    []tfile
}

type tfile struct {
	tmpl   string // template under templates/
	out    string // output path, itself a template
	perEnv bool
	when   func(p Params) bool
}

func always(Params) bool        { return true }
func withMetrics(p Params) bool { return p.Metrics }
func withSecret(p Params) bool  { return p.SecretStore != "" }
func withRoute(p Params) bool   { return p.Host != "" }

var Kinds = []Kind{
	{ID: "service", Title: "a new service: Kustomize base + overlays per env, Argo CD Application per env, NetworkPolicy, PDB, HPA, optional ExternalSecret, HTTPRoute, ServiceMonitor, PrometheusRule and Grafana dashboard, a runbook and a Backstage catalog entry",
		Needs:    []string{"name", "image"},
		Optional: []string{"namespace", "tag", "port", "envs", "repo_url", "project", "clusters", "health", "metrics", "metrics_path", "monitoring_namespace", "host", "gateway", "secret_store", "secret_key", "team", "apps_dir", "clusters_dir"},
		files: []tfile{
			{"service/kustomization.yaml", "[[.AppsDir]]/[[.Name]]/base/kustomization.yaml", false, always},
			{"service/serviceaccount.yaml", "[[.AppsDir]]/[[.Name]]/base/serviceaccount.yaml", false, always},
			{"service/deployment.yaml", "[[.AppsDir]]/[[.Name]]/base/deployment.yaml", false, always},
			{"service/service.yaml", "[[.AppsDir]]/[[.Name]]/base/service.yaml", false, always},
			{"service/hpa.yaml", "[[.AppsDir]]/[[.Name]]/base/hpa.yaml", false, always},
			{"service/pdb.yaml", "[[.AppsDir]]/[[.Name]]/base/pdb.yaml", false, always},
			{"service/networkpolicy.yaml", "[[.AppsDir]]/[[.Name]]/base/networkpolicy.yaml", false, always},
			{"service/externalsecret.yaml", "[[.AppsDir]]/[[.Name]]/base/externalsecret.yaml", false, withSecret},
			{"service/httproute.yaml", "[[.AppsDir]]/[[.Name]]/base/httproute.yaml", false, withRoute},
			{"service/servicemonitor.yaml", "[[.AppsDir]]/[[.Name]]/base/servicemonitor.yaml", false, withMetrics},
			{"service/prometheusrule.yaml", "[[.AppsDir]]/[[.Name]]/base/prometheusrule.yaml", false, withMetrics},
			{"service/dashboard.yaml", "[[.AppsDir]]/[[.Name]]/base/dashboard.yaml", false, withMetrics},
			{"service/overlay.yaml", "[[.AppsDir]]/[[.Name]]/overlays/[[.Env]]/kustomization.yaml", true, always},
			{"service/application.yaml", "[[.ClustersDir]]/[[.Env]]/[[.Name]].yaml", true, always},
			{"service/catalog-info.yaml", "[[.AppsDir]]/[[.Name]]/catalog-info.yaml", false, always},
			{"service/runbook.md", "docs/runbooks/[[.Name]].md", false, always},
		}},
	{ID: "ci", Title: "GitHub Actions build pipeline for a service: build, Trivy scan (fails on fixable critical/high), push, SBOM, keyless cosign signature and SBOM attestation, then a PR that pins the new image by digest in the first environment's overlay",
		Needs:    []string{"name", "image"},
		Optional: []string{"envs", "build_dir", "gitops_repo", "apps_dir"},
		files: []tfile{
			{"ci/build.yml", ".github/workflows/[[.Name]]-build.yml", false, always},
		}},
	{ID: "promote", Title: "GitHub Actions workflow (in the GitOps repo) that promotes the image a service runs in one environment to the next one as a PR, with the digest; run it by hand from the Actions tab",
		Needs:    []string{"name", "image"},
		Optional: []string{"envs", "apps_dir"},
		files: []tfile{
			{"promote/promote.yml", ".github/workflows/[[.Name]]-promote.yml", false, always},
		}},
	{ID: "repo", Title: "repo hygiene: Renovate (images, charts, Argo CD apps, actions pinned by digest), pre-commit (gitleaks, YAML, Terraform), CODEOWNERS, a PR template and a CI workflow that runs k8sh validate on every overlay a PR changes",
		Needs:    []string{},
		Optional: []string{"team", "apps_dir", "clusters_dir"},
		files: []tfile{
			{"repo/renovate.json", "renovate.json", false, always},
			{"repo/pre-commit-config.yaml", ".pre-commit-config.yaml", false, always},
			{"repo/CODEOWNERS", ".github/CODEOWNERS", false, always},
			{"repo/pull_request_template.md", ".github/pull_request_template.md", false, always},
			{"repo/validate.yml", ".github/workflows/validate.yml", false, always},
		}},
}

// File is one rendered output.
type File struct {
	Path    string `json:"path"`
	Content string `json:"content,omitempty"`
	Exists  bool   `json:"exists,omitempty"`
}

// Result of a render, and of a write when Write was called.
type Result struct {
	Kind     string   `json:"kind"`
	Params   Params   `json:"params"`
	Files    []File   `json:"files"`
	Written  []string `json:"written,omitempty"`
	Skipped  []string `json:"skipped,omitempty"`
	Validate []string `json:"validate,omitempty"`
	Next     []string `json:"next,omitempty"`
}

func KindByID(id string) (Kind, bool) {
	for _, k := range Kinds {
		if k.ID == id {
			return k, true
		}
	}
	return Kind{}, false
}

var (
	dns1123  = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`)
	imageRe  = regexp.MustCompile(`^[a-z0-9]([a-z0-9._-]*[a-z0-9])?(:[0-9]+)?(/[a-z0-9]([a-z0-9._-]*[a-z0-9])?)+$`)
	tagRe    = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,127}$`)
	hostRe   = regexp.MustCompile(`^([a-z0-9]([-a-z0-9]*[a-z0-9])?\.)+[a-z]{2,}$`)
	httpPath = regexp.MustCompile(`^/[A-Za-z0-9._~/-]*$`)
	repoRe   = regexp.MustCompile(`^[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+$`)
	dirRe    = regexp.MustCompile(`^[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+)*$`)
	keyRe    = regexp.MustCompile(`^[A-Za-z0-9_./-]+$`)
	teamRe   = regexp.MustCompile(`^@?[A-Za-z0-9_.-]+(/[A-Za-z0-9_.-]+)?$`)
	urlRe    = regexp.MustCompile(`^(https://|git@|ssh://)[A-Za-z0-9@:/._~-]+$`)
)

// Normalize fills defaults and rejects anything that could break the YAML or
// leave the output directory.
func Normalize(kind string, p Params) (Params, error) {
	k, ok := KindByID(kind)
	if !ok {
		return p, fmt.Errorf("unknown kind %q (one of: %s)", kind, kindIDs())
	}
	var errs []string
	bad := func(f string, a ...any) { errs = append(errs, fmt.Sprintf(f, a...)) }
	if p.Name == "" && contains(k.Needs, "name") {
		bad("name is required")
	} else if p.Name != "" && !dns1123.MatchString(p.Name) {
		bad("name %q: lowercase letters, digits and '-', at most 63", p.Name)
	}
	if p.Image == "" && contains(k.Needs, "image") {
		bad("image is required (registry/repository, without a tag)")
	} else if p.Image != "" {
		if strings.Contains(p.Image, "@") || (strings.Count(p.Image, ":") > 0 && !imageRe.MatchString(p.Image)) {
			bad("image %q: give registry/repository without a tag or digest; the tag goes in tag", p.Image)
		} else if !imageRe.MatchString(p.Image) {
			bad("image %q: expected registry/repository, e.g. ghcr.io/acme/api", p.Image)
		}
	}
	def := func(s *string, v string) {
		if *s == "" {
			*s = v
		}
	}
	def(&p.Namespace, p.Name)
	def(&p.Tag, "0.1.0")
	def(&p.Project, "default")
	def(&p.Health, "/healthz")
	def(&p.MetricsPath, "/metrics")
	def(&p.MonitoringNS, "monitoring")
	def(&p.AppsDir, "apps")
	def(&p.ClustersDir, "clusters")
	def(&p.BuildDir, ".")
	def(&p.Team, "@platform")
	def(&p.K8shVersion, Version)
	if p.Port == 0 {
		p.Port = 8080
	}
	if len(p.Envs) == 0 {
		p.Envs = []string{"dev", "staging", "prod"}
	}
	if p.Namespace != "" && !dns1123.MatchString(p.Namespace) {
		bad("namespace %q is not a valid name", p.Namespace)
	}
	if p.Tag == "latest" || !tagRe.MatchString(p.Tag) {
		bad("tag %q: give a real version; latest is never deployed", p.Tag)
	}
	if p.Port < 1 || p.Port > 65535 {
		bad("port %d out of range", p.Port)
	}
	seen := map[string]bool{}
	for _, e := range p.Envs {
		if !dns1123.MatchString(e) || seen[e] {
			bad("env %q is invalid or repeated", e)
		}
		seen[e] = true
	}
	for e, c := range p.Clusters {
		if !seen[e] {
			bad("clusters: %q is not one of the envs", e)
		}
		if !dns1123.MatchString(c) && c != "in-cluster" {
			bad("clusters: %q is not a valid Argo CD cluster name", c)
		}
	}
	if !dns1123.MatchString(p.Project) {
		bad("project %q is not a valid name", p.Project)
	}
	if !httpPath.MatchString(p.Health) || !httpPath.MatchString(p.MetricsPath) {
		bad("health and metrics_path must be URL paths starting with /")
	}
	if !dns1123.MatchString(p.MonitoringNS) {
		bad("monitoring_namespace %q is not a valid name", p.MonitoringNS)
	}
	if p.Host != "" {
		if !hostRe.MatchString(p.Host) {
			bad("host %q is not a DNS name", p.Host)
		}
		ns, name, ok := strings.Cut(p.Gateway, "/")
		if !ok || !dns1123.MatchString(ns) || !dns1123.MatchString(name) {
			bad("gateway must be namespace/name of the Gateway API Gateway the HTTPRoute attaches to (e.g. gateway-system/public)")
		}
	}
	if p.SecretStore != "" {
		if !dns1123.MatchString(p.SecretStore) {
			bad("secret_store %q is not a valid ClusterSecretStore name", p.SecretStore)
		}
		def(&p.SecretKey, p.Namespace+"/"+p.Name)
		if !keyRe.MatchString(p.SecretKey) {
			bad("secret_key %q: letters, digits, . _ / - only", p.SecretKey)
		}
	}
	if p.RepoURL != "" && !urlRe.MatchString(p.RepoURL) {
		bad("repo_url %q: https://, ssh:// or git@ URL", p.RepoURL)
	}
	if p.GitOpsRepo != "" && !repoRe.MatchString(p.GitOpsRepo) {
		bad("gitops_repo %q: owner/repo", p.GitOpsRepo)
	}
	if !teamRe.MatchString(p.Team) {
		bad("team %q: a GitHub @user or @org/team", p.Team)
	}
	if !strings.HasPrefix(p.Team, "@") {
		p.Team = "@" + p.Team
	}
	for _, d := range []string{p.AppsDir, p.ClustersDir, p.BuildDir} {
		if d != "." && (!dirRe.MatchString(d) || strings.Contains("/"+d+"/", "/../")) {
			bad("directory %q must be a relative path inside the repo", d)
		}
	}
	if len(errs) > 0 {
		return p, errors.New(strings.Join(errs, "; "))
	}
	return p, nil
}

type envData struct {
	Params
	Env      string
	EnvIndex int
	Cluster  string
	First    string
	Prod     bool
	MinR     int
	MaxR     int
	EnvHost  string
}

// Render produces the files of a kind. root, if set, marks files that already exist.
func Render(kind string, p Params, root string) (*Result, error) {
	p, err := Normalize(kind, p)
	if err != nil {
		return nil, err
	}
	k, _ := KindByID(kind)
	r := &Result{Kind: kind, Params: p}
	for _, f := range k.files {
		if !f.when(p) {
			continue
		}
		envs := []string{""}
		if f.perEnv {
			envs = p.Envs
		}
		for i, e := range envs {
			d := data(p, e, i)
			out, err := execTmpl(f.out, f.out, d)
			if err != nil {
				return nil, err
			}
			b, err := templatesFS.ReadFile(path.Join("templates", f.tmpl))
			if err != nil {
				return nil, err
			}
			content, err := execTmpl(f.tmpl, string(b), d)
			if err != nil {
				return nil, err
			}
			file := File{Path: path.Clean(out), Content: content}
			if root != "" {
				if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(file.Path))); err == nil {
					file.Exists = true
				}
			}
			r.Files = append(r.Files, file)
		}
	}
	r.Next = next(kind, p)
	if kind == "service" {
		for _, e := range p.Envs {
			r.Validate = append(r.Validate, path.Join(p.AppsDir, p.Name, "overlays", e))
		}
	}
	return r, nil
}

func data(p Params, env string, i int) envData {
	d := envData{Params: p, Env: env, EnvIndex: i, First: p.Envs[0], Cluster: "in-cluster"}
	if c, ok := p.Clusters[env]; ok {
		d.Cluster = c
	}
	last := len(p.Envs) - 1
	d.Prod = env != "" && (env == "prod" || env == "production" || (i == last && last > 0))
	switch {
	case d.Prod:
		d.MinR, d.MaxR = 3, 10
	case i == 0:
		d.MinR, d.MaxR = 1, 2
	default:
		d.MinR, d.MaxR = 2, 4
	}
	d.EnvHost = p.Host
	if p.Host != "" && env != "" && !d.Prod {
		d.EnvHost = env + "." + p.Host
	}
	return d
}

var funcs = template.FuncMap{
	"join":  strings.Join,
	"quote": func(s string) string { return fmt.Sprintf("%q", s) },
	"gw": func(s string, part int) string {
		a, b, _ := strings.Cut(s, "/")
		if part == 0 {
			return a
		}
		return b
	},
	"next": func(envs []string, i int) string {
		if i+1 < len(envs) {
			return envs[i+1]
		}
		return ""
	},
	"repoName":   func(s string) string { _, b, _ := strings.Cut(s, "/"); return b },
	"repoOwner":  func(s string) string { a, _, _ := strings.Cut(s, "/"); return a },
	"last":       func(s []string) int { return len(s) - 1 },
	"hasPrefix":  strings.HasPrefix,
	"trimPrefix": func(s, prefix string) string { return strings.TrimPrefix(s, prefix) },
	// registry is the host part of an image reference.
	"registry": func(image string) string { h, _, _ := strings.Cut(image, "/"); return h },
	// owner turns @org/team or @user into a Backstage owner name.
	"owner": func(team string) string {
		t := strings.TrimPrefix(team, "@")
		if _, b, ok := strings.Cut(t, "/"); ok {
			return b
		}
		return t
	},
	// runbookURL is the browsable base of an https GitHub/GitLab repo URL, or "".
	"runbookURL": func(repo string) string {
		if !strings.HasPrefix(repo, "https://") {
			return ""
		}
		return strings.TrimSuffix(strings.TrimSuffix(repo, "/"), ".git") + "/blob/main"
	},
}

// Version is the k8sh release the generated CI installs; main sets it.
var Version = "dev"

func execTmpl(name, text string, d any) (string, error) {
	t, err := template.New(name).Delims("[[", "]]").Funcs(funcs).Option("missingkey=error").Parse(text)
	if err != nil {
		return "", fmt.Errorf("template %s: %w", name, err)
	}
	var b bytes.Buffer
	if err := t.Execute(&b, d); err != nil {
		return "", fmt.Errorf("template %s: %w", name, err)
	}
	return b.String(), nil
}

func next(kind string, p Params) []string {
	switch kind {
	case "service":
		n := []string{
			"run validate_manifests on each overlay listed in validate",
			"the namespace must exist (or be created by the platform app); the Applications use CreateNamespace=false",
			"prune stays off in every Application: removing resources later needs a user grant at sync time",
		}
		if p.RepoURL == "" {
			n = append(n, "set repoURL in the Applications (repo_url was not given)")
		}
		if p.Metrics {
			n = append(n, "the HTTP alert and dashboard panels assume http_requests_total and http_request_duration_seconds; adjust them to the service's metric names")
		}
		if p.SecretStore != "" {
			n = append(n, fmt.Sprintf("put the secret's properties under %q in the store %q; list them in externalsecret.yaml (no values in Git)", p.SecretKey, p.SecretStore))
		}
		return n
	case "ci":
		n := []string{
			"allow GitHub Actions to create pull requests (Settings → Actions → General → Workflow permissions) or use a GitHub App token",
			"PRs opened with GITHUB_TOKEN do not start other workflows; use a GitHub App token if the GitOps repo's checks must run on them",
		}
		if p.GitOpsRepo != "" {
			n = append(n, fmt.Sprintf("create a GitHub App with contents and pull-requests write on %s; set the variable GITOPS_APP_ID and the secret GITOPS_APP_PRIVATE_KEY", p.GitOpsRepo))
		}
		if !strings.HasPrefix(p.Image, "ghcr.io/") {
			n = append(n, "the registry is not ghcr.io: replace the login step with the registry's OIDC login (aws-actions, azure/login, google-github-actions/auth); no long-lived keys")
		}
		return n
	case "promote":
		return []string{"put this workflow in the GitOps repo; run it from the Actions tab with from and to"}
	case "repo":
		return []string{"install the Renovate GitHub App on the repo", "run `pre-commit install` once per clone", "set CODEOWNERS to real teams"}
	}
	return nil
}

// Write creates the files under root. It never overwrites: a file that exists
// is skipped. root must be inside base (the working directory).
func Write(base, root string, r *Result) error {
	abs, err := Inside(base, root)
	if err != nil {
		return err
	}
	for i, f := range r.Files {
		dst := filepath.Join(abs, filepath.FromSlash(f.Path))
		if _, err := os.Lstat(dst); err == nil {
			r.Files[i].Exists = true
			r.Skipped = append(r.Skipped, f.Path)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		fh, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return err
		}
		_, err = fh.WriteString(f.Content)
		if cerr := fh.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
		r.Written = append(r.Written, f.Path)
	}
	return nil
}

// Inside resolves dir against base and refuses anything outside base.
func Inside(base, dir string) (string, error) {
	b, err := filepath.Abs(base)
	if err != nil {
		return "", err
	}
	if eb, err := filepath.EvalSymlinks(b); err == nil {
		b = eb
	}
	d := dir
	if d == "" {
		d = "."
	}
	if !filepath.IsAbs(d) {
		d = filepath.Join(b, d)
	}
	d = filepath.Clean(d)
	if ed, err := filepath.EvalSymlinks(d); err == nil {
		d = ed
	}
	rel, err := filepath.Rel(b, d)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%s is outside the working directory %s", dir, b)
	}
	return d, nil
}

// TemplateNames lists the embedded templates (for tests and docs).
func TemplateNames() []string {
	var n []string
	fs.WalkDir(templatesFS, "templates", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			n = append(n, strings.TrimPrefix(p, "templates/"))
		}
		return nil
	})
	sort.Strings(n)
	return n
}

func kindIDs() string {
	var s []string
	for _, k := range Kinds {
		s = append(s, k.ID)
	}
	return strings.Join(s, ", ")
}

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

// ParseClusters reads "dev=dev-eu,prod=prod-eu".
func ParseClusters(s string) (map[string]string, error) {
	if strings.TrimSpace(s) == "" {
		return nil, nil
	}
	m := map[string]string{}
	for _, kv := range strings.Split(s, ",") {
		k, v, ok := strings.Cut(strings.TrimSpace(kv), "=")
		if !ok || k == "" || v == "" {
			return nil, fmt.Errorf("clusters: %q is not env=cluster", kv)
		}
		m[k] = v
	}
	return m, nil
}

// SplitList reads "a,b,c".
func SplitList(s string) []string {
	var out []string
	for _, x := range strings.Split(s, ",") {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}
