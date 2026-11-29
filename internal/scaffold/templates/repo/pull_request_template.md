## What and why
<!-- One or two sentences. Link the issue or incident. -->

## Environments
- [ ] dev  - [ ] staging  - [ ] prod

## Checks
- [ ] `k8sh validate` passes on every changed overlay (the validate workflow runs it)
- [ ] Nothing is deleted or pruned, or it is listed here and a grant is planned for the sync
- [ ] Secrets are `ExternalSecret`s only; no values in Git
- [ ] Images are pinned (tag and digest), never `latest`

## Rollback
<!-- How to undo: revert this PR, or the previous image tag. -->
