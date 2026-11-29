---
description: Promote a service's image from one environment to the next as a PR (tag and digest), with a health check first
argument-hint: "<service> <from-env> <to-env>, e.g. 'payments-api staging prod'"
---

Promote through Git: $ARGUMENTS

1. Find the service's overlays (`apps/<service>/overlays/<env>/kustomization.yaml` by default; follow the repo's layout) and read the image entry (`newTag`, `digest`) in the source env. Refuse if the source has no pinned tag, or if it is the same as the target already.
2. **Check the source env is healthy** before promoting: `argo_apps` (Synced and Healthy for `<service>-<from>`), `rca_collect` on its namespace, and `rca_history` for anything that opened since that image rolled out. If something is wrong, say so and stop unless the user still wants to go ahead.
3. Show what changes: target env, old → new tag and digest, and the commits between them when the source repo is available (`git log <old>..<new>` on tags, or the CI run linked in the image's PR).
4. Create the branch `k8sh/<service>-<to>-<tag>`, set the target overlay's image `newTag` and `digest` (only those two fields), and run `validate_manifests` on the target overlay.
5. Commit `promote(<service>): <from> -> <to> (<tag>)`, then ask before pushing and opening the PR. After merge Argo CD syncs the target; nothing is applied from here.

If the repo has the `<service>-promote` workflow (from `scaffold kind: promote`), tell the user they can run it from the Actions tab instead.
