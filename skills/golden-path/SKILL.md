---
name: golden-path
description: Create new services, CI pipelines, image promotion and repo hygiene from k8sh's fixed templates (the scaffold tool) instead of writing them by hand. Use when the user wants a new service or app deployed, a build/CI pipeline, promotion between environments, Renovate or pre-commit, or asks "how should we set this up".
---

# Golden path

Repeatable things come from templates, not from scratch: the `scaffold` MCP tool (or `k8sh scaffold`) renders the same files for the same parameters, already hardened and already passing validation. Your job is choosing parameters that fit the repo and explaining the result; edit the generated files only where the repo or the user needs something the template doesn't cover.

## Kinds
| kind | what it writes | where |
|---|---|---|
| `service` | `apps/<name>/base` (Deployment, Service, ServiceAccount, HPA, PDB, NetworkPolicy; ExternalSecret with `secret_store`; HTTPRoute with `host` + `gateway`; ServiceMonitor, PrometheusRule and Grafana dashboard with `metrics`), `apps/<name>/overlays/<env>`, `clusters/<env>/<name>.yaml` Argo CD Applications, `docs/runbooks/<name>.md`, `catalog-info.yaml` | GitOps repo |
| `ci` | `.github/workflows/<name>-build.yml`: build → Trivy (fails on fixable critical/high) → push → SBOM → keyless cosign sign + SBOM attestation → PR pinning `tag@digest` in the first env | service repo |
| `promote` | `.github/workflows/<name>-promote.yml`: copies tag and digest from one env to the next as a PR (manual run) | GitOps repo |
| `repo` | `renovate.json`, `.pre-commit-config.yaml`, `CODEOWNERS`, PR template, `validate.yml` (k8sh validate on changed overlays) | either |

## Rules
- **Preview, then write.** `write: false` first; show the file list and parameters. Write only after the user agreed, on a branch. Existing files are never overwritten: they come back as `skipped`; merge by hand if needed.
- **Match the repo.** Read the layout and pass `apps_dir`, `clusters_dir`, `envs` (promotion order), `clusters` (`env=argo-cluster-name`), `project`. Reuse the existing `ClusterSecretStore`, Gateway and team names. Don't invent a second convention next to an existing one.
- **Validate everything it lists.** `validate_manifests` on each path in `validate`; required stages must pass before a PR.
- **Read `next`.** It lists what the templates can't know: the namespace must exist, the metric names the alerts assume, which keys go in the secret store, the GitHub App or Actions setting CI needs. Pass these on to the user.

## What the templates decide (don't undo without a reason)
- Images: base and overlays pin a tag; CI pins `tag@digest`; `latest` is refused.
- Replicas belong to the HPA (dev 1–2, middle envs 2–4, prod 3–10); the Deployment has no `replicas`.
- PDB `maxUnavailable: 1` with `unhealthyPodEvictionPolicy: AlwaysAllow`: drains never block.
- Pod security: non-root, read-only root filesystem, no privilege escalation, all capabilities dropped, `RuntimeDefault` seccomp, no service account token.
- Argo CD: `prune: false`, `selfHeal: true`, `CreateNamespace=false`, no resources finalizer. Removing resources later needs a user grant at sync time.
- CI: actions pinned by commit SHA (Renovate keeps them current), `id-token: write` only for keyless signing, no registry or signing keys stored; a non-GHCR registry should use its OIDC login.
- Promotion is a PR per environment. Production is never updated by CI directly.

## CI/CD principles when the templates don't fit
- Build once, promote the same digest; never rebuild per environment.
- Scan before push; sign and attest after push; verify signatures at admission (Kyverno `verifyImages`) once all images are signed.
- The GitOps repo is the only deploy path. CI writes PRs to it, never `kubectl` or `argocd` calls.
- Credentials: OIDC federation from the CI to the cloud or registry; a GitHub App for cross-repo PRs; nothing long-lived in repo secrets if avoidable.
