package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/subzone/devops-assistant/internal/scaffold"
)

// runScaffold renders a golden-path template set into the working directory.
// It never overwrites a file: existing ones are listed as skipped.
func runScaffold(args []string) {
	if len(args) == 0 || args[0] == "list" || args[0] == "-h" || args[0] == "--help" {
		fmt.Println("k8sh scaffold <kind> [flags]   kinds:")
		for _, k := range scaffold.Kinds {
			fmt.Printf("  %-8s %s\n           needs: %s; optional: %s\n", k.ID, k.Title, dash(strings.Join(k.Needs, ", ")), strings.Join(k.Optional, ", "))
		}
		fmt.Println("\nflags: k8sh scaffold <kind> -h")
		return
	}
	kind := args[0]
	fs := flag.NewFlagSet("scaffold "+kind, flag.ExitOnError)
	var p scaffold.Params
	fs.StringVar(&p.Name, "name", "", "service name")
	fs.StringVar(&p.Namespace, "namespace", "", "namespace (default: name)")
	fs.StringVar(&p.Image, "image", "", "image registry/repository, without a tag")
	fs.StringVar(&p.Tag, "tag", "", "initial image tag (default 0.1.0)")
	fs.IntVar(&p.Port, "port", 0, "container port (default 8080)")
	envs := fs.String("envs", "", "environments in promotion order (default dev,staging,prod)")
	fs.StringVar(&p.RepoURL, "repo-url", "", "GitOps repo URL for the Argo CD Applications")
	fs.StringVar(&p.Project, "project", "", "Argo CD project (default default)")
	clusters := fs.String("clusters", "", "Argo CD destination per env, e.g. dev=dev-eu,prod=prod-eu (default in-cluster)")
	fs.StringVar(&p.Health, "health", "", "probe path (default /healthz)")
	fs.BoolVar(&p.Metrics, "metrics", false, "add ServiceMonitor, PrometheusRule and a Grafana dashboard")
	fs.StringVar(&p.MetricsPath, "metrics-path", "", "metrics path (default /metrics)")
	fs.StringVar(&p.MonitoringNS, "monitoring-namespace", "", "namespace Prometheus runs in (default monitoring)")
	fs.StringVar(&p.Host, "host", "", "public hostname (adds a Gateway API HTTPRoute; non-prod envs get <env>.<host>)")
	fs.StringVar(&p.Gateway, "gateway", "", "namespace/name of the Gateway the HTTPRoute attaches to")
	fs.StringVar(&p.SecretStore, "secret-store", "", "ClusterSecretStore name (adds an ExternalSecret)")
	fs.StringVar(&p.SecretKey, "secret-key", "", "key in the secret store (default <namespace>/<name>)")
	fs.StringVar(&p.Team, "team", "", "owning GitHub team, e.g. @acme/payments (default @platform)")
	fs.StringVar(&p.AppsDir, "apps-dir", "", "apps directory (default apps)")
	fs.StringVar(&p.ClustersDir, "clusters-dir", "", "Argo CD Applications directory (default clusters)")
	fs.StringVar(&p.GitOpsRepo, "gitops-repo", "", "ci: owner/repo of a separate GitOps repo (default: this repo)")
	fs.StringVar(&p.BuildDir, "build-dir", "", "ci: Docker build context (default .)")
	dir := fs.String("dir", ".", "where to write, inside the working directory")
	dry := fs.Bool("dry-run", false, "print the files instead of writing them")
	asJSON := fs.Bool("json", false, "JSON output")
	fs.Parse(args[1:])
	p.Envs = scaffold.SplitList(*envs)
	m, err := scaffold.ParseClusters(*clusters)
	if err != nil {
		fail(err.Error())
	}
	p.Clusters = m

	wd, _ := os.Getwd()
	root, err := scaffold.Inside(wd, *dir)
	if err != nil {
		fail(err.Error())
	}
	r, err := scaffold.Render(kind, p, root)
	if err != nil {
		fail(err.Error())
	}
	if !*dry {
		if err := scaffold.Write(wd, *dir, r); err != nil {
			fail(err.Error())
		}
	}
	if *asJSON {
		if !*dry {
			for i := range r.Files {
				r.Files[i].Content = ""
			}
		}
		json.NewEncoder(os.Stdout).Encode(r)
		return
	}
	if *dry {
		for _, f := range r.Files {
			mark := ""
			if f.Exists {
				mark = "  (exists, would be skipped)"
			}
			fmt.Printf("--- %s%s\n%s\n", f.Path, mark, f.Content)
		}
	} else {
		for _, f := range r.Written {
			fmt.Println("+ " + f)
		}
		for _, f := range r.Skipped {
			fmt.Println("= " + f + "  (exists, left as is)")
		}
	}
	if len(r.Validate) > 0 {
		fmt.Println("\nvalidate:")
		for _, v := range r.Validate {
			fmt.Println("  k8sh validate " + v)
		}
	}
	if len(r.Next) > 0 {
		fmt.Println("\nnext:")
		for _, n := range r.Next {
			fmt.Println("  - " + n)
		}
	}
}
