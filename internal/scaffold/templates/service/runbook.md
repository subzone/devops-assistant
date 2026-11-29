# [[.Name]] runbook

Owner: [[.Team]] · Namespace: `[[.Namespace]]` · Environments: [[join .Envs ", "]]

- Manifests: `[[.AppsDir]]/[[.Name]]/` (base and overlays). Argo CD apps: [[range $i, $e := .Envs]][[if $i]], [[end]]`[[$.Name]]-[[$e]]`[[end]]
- Alerts: [[if .Metrics]]`[[.AppsDir]]/[[.Name]]/base/prometheusrule.yaml`; dashboard uid `svc-[[.Name]]`[[else]]none yet (scaffold with metrics to add them)[[end]]
- Every change goes through a PR. Deleting pods, scaling to zero, rollbacks and prunes need a grant the user issues in their own terminal.

## First look
`/devops-assistant:rca [[.Namespace]]`, or in the k8s pane: Cluster → `[[.Namespace]]` → `deploy/[[.Name]]`.

## crashloop
Pods restart again and again. Read the previous container's logs and its last state (`OOMKilled`, exit code). A bad config or secret shows at start; a bad image shows on every pod after a rollout. Fix forward in Git, or put the previous image back in the overlay through a PR.

## replicas-unavailable
Pods are Pending or not Ready. Pending: read the events (resources, node selectors, quotas, volumes). Not Ready: the readiness probe on `[[.Health]]` fails; read the logs and check dependencies.

## memory
Usage is near the memory limit (256Mi in the base). Check the trend on the dashboard. If the growth is expected, raise the limit in the overlay through a PR; otherwise look for a leak.

## errors
More than 5% of requests answer 5xx. Compare with the last deploy (Argo CD history) and with the health of dependencies. Roll back by setting the previous image in the overlay through a PR.

## Notes
<!-- What incidents taught us goes here. -->
