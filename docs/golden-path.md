# Golden paths: new services, CI and promotion

New services, build pipelines, promotion and repo hygiene come from fixed templates instead of being written from scratch each time. `k8sh scaffold` (and the `scaffold` MCP tool Claude uses) renders the same files for the same parameters. The output is hardened and passes the validation pipeline, so reviews focus on what's specific to the service.

```
/devops-assistant:new-service "payments-api ghcr.io/acme/payments-api, port 8080, metrics, secrets from vault, public at pay.acme.dev"
/devops-assistant:promote "payments-api staging prod"
```

## What `/new-service` does
1. Reads the repo: where apps and Argo CD Applications live, env names, the `ClusterSecretStore`, Gateway, Argo CD project and cluster names already in use.
2. Asks once for what it can't find (image, port, health path, host, metrics, secrets, team).
3. Previews the files, then writes them on a branch `k8sh/new-<name>`. Existing files are never overwritten; they are listed as skipped.
4. Runs `validate_manifests` on every overlay until required stages pass.
5. Offers the CI pipeline, the promotion workflow and repo hygiene.
6. Commits, then asks before pushing and opening the PR.

## The templates
| Kind | Files | Goes in |
|---|---|---|
| `service` | `apps/<name>/base/`: Deployment, Service, ServiceAccount, HPA, PDB, NetworkPolicy; ExternalSecret (`--secret-store`), HTTPRoute (`--host` + `--gateway`), ServiceMonitor + PrometheusRule + Grafana dashboard (`--metrics`). `apps/<name>/overlays/<env>/`. `clusters/<env>/<name>.yaml` (Argo CD Application). `docs/runbooks/<name>.md`, `apps/<name>/catalog-info.yaml` (Backstage) | GitOps repo |
| `ci` | `.github/workflows/<name>-build.yml` | service repo |
| `promote` | `.github/workflows/<name>-promote.yml` | GitOps repo |
| `repo` | `renovate.json`, `.pre-commit-config.yaml`, `.github/CODEOWNERS`, `.github/pull_request_template.md`, `.github/workflows/validate.yml` | either |

`k8sh scaffold list` shows every kind with its parameters; `--dry-run` prints the files instead of writing them.

### Defaults the service template sets
- **Images:** base and overlays pin a tag, CI pins `tag@digest`; `latest` is refused.
- **Scaling:** the HPA owns replicas: the first env 1–2, middle envs 2–4, prod (or the last env) 3–10.
- **Disruption:** PDB `maxUnavailable: 1` with `unhealthyPodEvictionPolicy: AlwaysAllow`, so node drains never block. Pods spread over zones and nodes.
- **Pod security:** non-root (uid 10001), read-only root filesystem with an `emptyDir` `/tmp`, no privilege escalation, all capabilities dropped, `RuntimeDefault` seccomp, no service account token.
- **Probes:** startup, readiness and liveness on `--health` (default `/healthz`).
- **Network:** ingress only from the namespace itself, the Gateway's namespace and Prometheus.
- **Argo CD:** `prune: false`, `selfHeal: true`, `CreateNamespace=false`, retries, and no resources finalizer (deleting the Application never deletes the workload).
- **Alerts:** crashlooping, unavailable replicas, memory near the limit, and 5xx ratio. The 5xx alert assumes `http_requests_total`; each alert links its runbook section.
- **Hostnames:** prod uses `--host`, other envs get `<env>.<host>`.

Every rendered overlay passes kubeconform (strict, with the CRD schemas), kube-linter and the k8sh pipeline; the package tests run kustomize and the pipeline on them.

### The pipeline (`ci`)
build → Trivy (fails on fixable critical/high) → push → SBOM (SPDX) → keyless cosign signature and SBOM attestation → a PR that pins `tag@digest` in the first env's overlay.
- Actions are pinned by commit SHA; Renovate keeps them current.
- `id-token: write` is used only for keyless signing; no registry or signing keys are stored.
- GHCR logs in with `GITHUB_TOKEN`. For ECR, ACR or Artifact Registry, replace the login step with the registry's OIDC login.
- With `--gitops-repo owner/repo`, the PR goes to the separate GitOps repo through a GitHub App token (`GITOPS_APP_ID`, `GITOPS_APP_PRIVATE_KEY`). Otherwise it uses the same repo with `GITHUB_TOKEN`; allow Actions to create pull requests in the repo settings.

### Promotion (`promote`, `/promote`)
- The same digest moves env by env, each step as a PR; nothing is rebuilt.
- The workflow is run by hand from the Actions tab (from → to).
- `/devops-assistant:promote` does the same from Claude. Before promoting it checks that the source env is healthy (Argo CD, RCA, RCA history) and shows what changes.

### Repo hygiene (`repo`)
- **Renovate:** Argo CD charts, Kubernetes images and GitHub Actions pinned by digest. Service images are left to CI and promotion. Major updates wait for approval, and actions are grouped weekly.
- **pre-commit:** YAML/JSON checks, private-key detection, gitleaks, `terraform fmt` and tflint.
- **CODEOWNERS** and a PR template with the GitOps checklist.
- **`validate.yml`:** installs the matching k8sh release (checksum verified) and validates every overlay a PR changes.

## Safety
Scaffolding writes only new files inside the working directory: paths outside it (including through symlinks) are refused, existing files are skipped, and every write is recorded in the audit log. Nothing touches a cluster; the result goes through the normal [GitOps flow](gitops.md).
