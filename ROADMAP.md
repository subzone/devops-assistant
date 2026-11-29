# Roadmap

What shipped is in [CHANGELOG.md](CHANGELOG.md). Next, roughly in order:

| Milestone | Scope |
|---|---|
| **0.7.x Golden paths, rest** | `platform` kind: app-of-apps, AppProjects per team, the standard add-ons (cert-manager, external-dns, a Gateway API controller, External Secrets, Kyverno baseline policies, kube-prometheus-stack); `landing-zone` kind per cloud as Terraform/OpenTofu (network, cluster, OIDC/workload identity, remote state, budgets); GitLab CI and Azure Pipelines variants of `ci`; Kargo or Argo CD Image Updater as a promotion option; SLOs as code (Sloth/Pyrra) next to the PrometheusRule; Dockerfile templates per language (distroless, non-root) |
| **0.7.x Operations, rest** | Validation view in the pane; Grafana panel links; alert hand-off (Slack, PagerDuty via their MCP servers); incident export to GitHub issues; a Setup view in the pane fed by `doctor`; pane hotkeys for actions; Revoke all and grant countdowns in the Lock tab |
| **0.8 Scheduled reports and drift** | Checks that run on their own (CI or `/schedule`) and end as a GitHub issue or PR instead of a chat answer: nightly security posture diff ("2 new public buckets since yesterday"); weekly cost report with anomaly alerts; drift (scheduled `terraform plan`, Argo CD apps out of sync for long, live vs Git); upgrade readiness (deprecated APIs via pluto/kubent, chart and add-on drift via nova, certificate expiry, Kubernetes versions near end of life); a recurring incident in RCA history becomes a PR with a runbook section and an alert. One fixed layout per report so weeks compare. An eval suite for the skills (`claude plugin eval`) in CI |
| **0.9 Hard isolation** | k8sh daemon as a separate OS user, grants in memory, socket peer-credential checks; a short-lived break-glass token via TokenRequest per grant (closes the same-user limit in [SECURITY.md](SECURITY.md)) |
| **0.10 GitOps write path** | live-vs-rendered diff with prune detection, PR creation (GitHub first) from the change flows |
| **0.11 Security, compliance, secrets** | image scanning and SBOMs in the cluster (Trivy/Grype/Syft), kube-bench via a GitOps Job, RBAC analysis, cosign verification at admission; Kyverno policy authoring (audit → enforce); findings mapped to CIS, SOC 2 and ISO 27001 controls with evidence collection; secrets lifecycle (rotation age, unused ExternalSecrets, setting up secret stores) |
| **0.12 Live verification** | Argo Rollouts analysis, smoke tests, SLO deltas via Prometheus/Grafana MCP |
| **0.13 Resilience** | capacity (rightsizing loops, k6), chaos (Chaos Mesh/Litmus via Argo Workflows, SLO abort), DR/HA (Velero drills, RTO/RPO, rebuild-from-Git); all destructive paths behind grants |
| **0.14 Claude Desktop** | `.mcpb` packaging, MCP Apps views, elicitation confirmations |
| **0.15 Fleet ops** | CRD explorer, inference (KServe/vLLM), upgrades for AKS/EKS/GKE and on-prem via Ansible |
