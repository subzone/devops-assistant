---
description: Create a new service the golden-path way — manifests per env, Argo CD apps, alerts, dashboard, runbook, CI pipeline — as a PR
argument-hint: "<name and image, e.g. 'payments-api ghcr.io/acme/payments-api, port 8080, metrics, secrets from vault'>"
---

Create a new service from the `scaffold` templates: $ARGUMENTS

Follow the `golden-path` skill.

1. **Look first.** Confirm you are in the GitOps repo (or the service repo, for CI only). Read its layout: where apps and Argo CD Applications live, existing env names, how other services name things, which `ClusterSecretStore`, Gateway, Argo CD project and cluster names are used (`argo_apps`, `k8s_get` on `clustersecretstores`/`gateways` when a context is available). Reuse what exists; pass `apps_dir`, `clusters_dir`, `envs`, `clusters`, `project`, `gateway` and `secret_store` to match.
2. **Ask once** for what you can't find, in one question: image, port, health path, public host, metrics, secrets, owning team. Don't ask about anything the repo already answers.
3. **Preview.** Call `scaffold` with `kind: service` and `write: false`. Show the file list and the parameters you chose, not the full contents. Point out files that already exist; they are skipped, never overwritten.
4. **Branch and write.** Create the branch `k8sh/new-<name>`, then call `scaffold` again with `write: true`.
5. **Validate.** Run `validate_manifests` on every path in `validate` (with `context` for a server dry-run when a non-prod context exists). Fix the generated files until required stages pass.
6. **CI and promotion (offer).** If the service's source repo is GitHub, offer `kind: ci` (written in the service repo, `gitops_repo` set when the GitOps repo is separate) and `kind: promote` (written in the GitOps repo). Offer `kind: repo` when the repo has no Renovate, pre-commit or CODEOWNERS yet.
7. **Hand over.** Show the diff summary and the `next` notes from `scaffold` (namespace, metric names, secret keys, GitHub App, Actions settings). Commit, then ask before pushing and opening the PR.

Never apply to a cluster, never create a `Secret` with data, never set `prune: true`.
