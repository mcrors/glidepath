# GP-6 CI/CD pipeline in Jenkins

| Field | Value |
| --- | --- |
| Milestone | M1, walking skeleton on k3s |
| Status | Open |
| Branch | `GP-6-ci-cd-pipeline` |
| Depends on | GP-5 |

## Goal

Make a merge to `main` test, build, push and deploy Glidepath with no manual step. A push to any other branch runs the tests only.

## Background

- The homelab Jenkins scans the `mcrors` GitHub account every 10 to 15 minutes. It runs the `Jenkinsfile` of each repo and branch that has changes.
- Jenkins runs each build in a pod on the k3s cluster, through the Kubernetes plugin. The pod has no Docker daemon.
- GP-5 deploys the app by hand first. This ticket automates the same steps.

## Scope

### `Jenkinsfile` at the repo root

The pipeline uses a pod agent with three containers:

| Container | Use |
| --- | --- |
| `golang:1.27` | `make check` |
| BuildKit, rootless if the cluster allows it | Image build and push |
| A small image with `kubectl` and `kustomize` | Deploy |

| Stage | Branches | Action |
| --- | --- | --- |
| Test | All | `make check`. |
| Build and push | `main` only | BuildKit builds `linux/amd64` and `linux/arm64` and pushes `docker.io/rhoulihan/glidepath:<short commit hash>`. |
| Deploy | `main` only | `kustomize edit set image` in the workspace copy of `deploy/`, then `kubectl apply -k deploy/`, then `kubectl -n glidepath rollout status deployment/glidepath --timeout=120s`. |
| Smoke test | `main` only | `curl -fsS https://glidepath.houli.eu/healthz`. |

These are the rules:

- **Image tag.** The short commit hash, the same value that `make image` uses. Jenkins never pushes a `-dirty` tag or `latest`.
- **No QEMU.** The Dockerfile build stage runs on the native platform and cross-compiles Go. The run stage has no `RUN` step. BuildKit can build both platforms without CPU emulation.
- **No commit back.** Jenkins does not commit the new image tag to git. A commit from Jenkins would start a new scan and a new build.
- **Failure.** A failed stage stops the pipeline. If the rollout does not become ready, the fix is a new commit or `kubectl -n glidepath rollout undo deployment/glidepath`.

### Credentials and access

- **Docker Hub.** A Jenkins credential with a Docker Hub access token for `rhoulihan`, with read and write scope. Not the account password.
- **Kubernetes.** A ServiceAccount for the agent pod, with a Role and a RoleBinding in the `glidepath` namespace only. The Role allows `get`, `list`, `watch`, `create`, `update` and `patch` on Deployments, Services, Ingresses and PersistentVolumeClaims, and `get` and `list` on Pods for the rollout status.
- **No cluster scope.** The pipeline does not create the namespace or the EODHD Secret. They exist from GP-5. The pipeline applies a kustomization that leaves out `namespace.yaml`, or `namespace.yaml` moves to a separate one-time folder.
- The RBAC manifests go in `deploy/ci/`. You apply them one time by hand. They are not part of the app kustomization.

## Open before start

Look at the homelab setup on the homelab network, and fill in these items:

1. The name of the Kubernetes cloud in Jenkins, and the namespace where the agent pods run.
2. Whether the cluster allows rootless BuildKit in an agent pod, or needs a privileged pod or a BuildKit daemon in the cluster.
3. The credential IDs that Jenkins uses, or new ones to create.
4. How other repos with a `Jenkinsfile` on this Jenkins do the same steps, if any do. Copy their pattern where possible.

## Out of scope

- GitOps tools such as Argo CD or Flux.
- Release tags and a release process.
- Notifications.

## Acceptance criteria

1. A push to a ticket branch runs the Test stage only. A failed test marks the build as failed in Jenkins.
2. A merge to `main` runs all four stages within one scan interval.
3. After the run, `docker buildx imagetools inspect docker.io/rhoulihan/glidepath:<hash>` shows both platforms.
4. After the run, the pod in the cluster uses the image with the new hash, and the page footer shows the same hash.
5. The Kubernetes credentials cannot change anything outside the `glidepath` namespace. A test with `kubectl auth can-i` as the ServiceAccount proves this.
6. The Jenkins log does not show the Docker Hub token or the EODHD key.

## References

- [GP-4 Container image](GP-4-container-image-DONE.md)
- [GP-5 k3s manifests and first deploy](GP-5-k3s-deploy.md)
- [LLD: Container image and build](../LLD.md#container-image-and-build)
- [LLD: k3s manifests](../LLD.md#k3s-manifests)
