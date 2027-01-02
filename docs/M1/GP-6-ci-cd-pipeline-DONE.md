# GP-6 CI/CD pipeline in Jenkins

| Field | Value |
| --- | --- |
| Milestone | M1, walking skeleton on k3s |
| Status | Done |
| Branch | `GP-6-ci-cd-pipeline` |
| Depends on | GP-7, the `docker-nuc` pod template and the `glidepath-kubeconfig` credential in `home-lab` |

## Goal

Make a merge to `main` test, build, push and deploy Glidepath with no manual step. A push to any other branch runs the tests only.

## Background

- The homelab Jenkins scans the `mcrors` GitHub account every 15 minutes. It runs the `Jenkinsfile` of each repo and branch that has changes. It discovers branches and same-repo pull requests, and no fork pull requests.
- Jenkins runs each build in a pod on the k3s cluster, through the Kubernetes plugin. The cloud is `kubernetes`, and the agent pods run in the `jenkins` namespace.
- The `home-lab` repo deploys Jenkins with Ansible and the `jenkinsci/jenkins` Helm chart, in `infra/roles/jenkins/`.
- GP-7 deployed the app by hand. This ticket automates the deploy of a new image.

## Scope

### Build pod

The pipeline uses the `docker-nuc` pod template, with the `docker-nuc` label. `home-lab` defines it. It runs on `lib-nuc-01`, which is `amd64`:

| Container | Use |
| --- | --- |
| `jnlp` | Jenkins agent process |
| `golang:1.27` | `make check` |
| `dind`, privileged, bound to `127.0.0.1:2375` | Docker daemon |
| `docker` | Docker client with `buildx` |

- **Why Docker-in-Docker.** The `docker-arm64` template and the `nfty-signal-bridge` pipeline already use it on this cluster. Rootless BuildKit is not tested on this cluster, and it does not change the memory needs.
- **Why the nuc.** A cold compile of the pure-Go SQLite driver peaks at about 800 MB in one process, and `go test -race` at about 1 GB. BuildKit builds the two platforms in parallel. The template on the pis has a 1 GiB limit for `dind`. `docker-nuc` gives `dind` and `golang` 4 GiB and 4 CPU each.
- **`arm64` from an `amd64` node.** The Dockerfile build stage runs on the build platform and cross-compiles Go for the target platform. The run stage has only `COPY` steps. So the nuc builds the `arm64` image with no emulation.

### `Jenkinsfile` at the repo root

| Stage | Branches | Action |
| --- | --- | --- |
| Test | All | `make check` in the `golang` container. |
| Build and push | `main` only | Wait for the Docker daemon. Create a `buildx` builder with the `docker-container` driver. Build `linux/amd64` and `linux/arm64` and push `docker.io/rhoulihan/glidepath:<short commit hash>`. |
| Deploy | `main` only | With `kubectl` run through `dind`: `kubectl -n glidepath set image deployment/glidepath glidepath=docker.io/rhoulihan/glidepath:<short commit hash>`, then `kubectl -n glidepath rollout status deployment/glidepath --timeout=120s`. |
| Smoke test | `main` only | `curl -fsS https://glidepath.houli.eu/healthz`. |

These are the rules:

- **Image tag.** The short commit hash, the same value that `make image` uses. Jenkins never pushes a `-dirty` tag or `latest`.
- **`buildx` builder.** The plain Docker driver inside `dind` cannot push a multi-platform image, so the pipeline creates a `docker-container` builder.
- **Image only.** The pipeline changes the image of the Deployment and nothing else. You apply a change to the manifests by hand, with `make deploy`.
- **No commit back.** Jenkins does not commit the new image tag to git. A commit from Jenkins would start a new scan and a new build.
- **Failure.** A failed stage stops the pipeline. If the rollout does not become ready, the fix is a new commit or `kubectl -n glidepath rollout undo deployment/glidepath`.

### Credentials and access

- **Docker Hub.** The existing `dockerhub` credential: an access token for `rhoulihan`. A personal Docker Hub token cannot be limited to one repository, so it can write to all of them.
- **Kubernetes.** The ServiceAccount `glidepath-deployer` in the `glidepath` namespace. Its Role allows `get`, `list`, `watch` and `patch` on the Deployment named `glidepath` only. It cannot read Secrets or Pods, and it cannot change the Ingress, the volume or any other object.
- **Token.** A long-lived ServiceAccount token from the Secret `glidepath-deployer-token`. A kubeconfig with this token, the cluster CA and the server `https://kubernetes.default.svc` goes into Ansible Vault in `home-lab`. JCasC defines it as the secret file credential `glidepath-kubeconfig`. The Deploy stage uses it with `withCredentials` only. To rotate it, delete and apply the token Secret again, and replace the vault value.
- **Credential scope.** JCasC can define a credential as global, or on the `mcrors` org folder. It cannot define one on the Glidepath folder, because the org scan creates that folder. So every repo in the account can use `glidepath-kubeconfig`. The Role is what limits the damage of a misuse: the token can change the image of one Deployment.
- **Branches.** Jenkins cannot limit a credential to one branch. A `when { branch 'main' }` condition in the `Jenkinsfile` is a convenience, because a branch can change its own `Jenkinsfile`. The control is that only the owner can push to the repo, and that Jenkins does not build fork pull requests.
- **No cluster scope.** The pipeline does not create the namespace, the EODHD Secret or the RBAC objects.
- **RBAC manifests.** `deploy/ci/` holds the ServiceAccount, the Role, the RoleBinding and the token Secret. You apply them one time by hand with `kubectl apply -f deploy/ci/`. They are not part of the app kustomization. Applied on 2026-12-31.

## Open before start

1. ~~The name of the Kubernetes cloud in Jenkins, and the namespace where the agent pods run.~~ `kubernetes`, namespace `jenkins`.
2. ~~Whether the cluster allows rootless BuildKit in an agent pod.~~ Not needed: Docker-in-Docker, as the other pipeline uses.
3. ~~The credential IDs that Jenkins uses, or new ones to create.~~ `dockerhub` exists. `glidepath-kubeconfig` is new.
4. ~~How other repos with a `Jenkinsfile` on this Jenkins do the same steps.~~ `nfty-signal-bridge` builds and pushes with `docker` after a wait for the daemon. It has no test or deploy stage.
5. ~~Where `kubectl` comes from in the Deploy stage.~~ A pinned `registry.k8s.io/kubectl:v1.32.13` image, run through `dind` with the credential file mounted read-only. A test build on 2026-12-31 authenticated as `glidepath-deployer`, and Jenkins masked the file path in the log.
6. ~~How the `newTag` in `deploy/kustomization.yaml` and a manual `kubectl apply -k deploy/` stay in step with the image that the pipeline deploys.~~ `make deploy` reads the live image from the cluster and applies the manifests with that tag, with server-side apply as the field manager `glidepath-make-deploy`. A `kubectl apply --server-side -k deploy/` with a stale tag then fails with a conflict. A client-side `kubectl apply -k deploy/` still rolls back to the tag in git, so the README names `make deploy` as the only manual path. `newTag` stays in git as the fallback for the first deploy. A missing tag would give `:latest`, and with `Recreate` a failed pull is an outage.

## Out of scope

- GitOps tools such as Argo CD or Flux.
- Release tags and a release process.
- Notifications.

## Acceptance criteria

1. A push to a ticket branch runs the Test stage only. A failed test marks the build as failed in Jenkins.
2. A merge to `main` runs all four stages within one scan interval.
3. After the run, `docker buildx imagetools inspect docker.io/rhoulihan/glidepath:<hash>` shows both platforms.
4. After the run, the pod in the cluster uses the image with the new hash, and the page footer shows the same hash.
5. The Kubernetes credential can change only the image of the `glidepath` Deployment. `kubectl auth can-i` as the ServiceAccount proves this. Done on 2026-12-31: allowed `get`, `watch` and `patch` on `deployment/glidepath`; denied for other Deployments, `create`, `update`, `delete`, Secrets, Pods, `pods/exec`, the Ingress, the PVC, RoleBindings and other namespaces. `set image` and `rollout status` work as the ServiceAccount.
6. During the first build, the pod has the `docker-nuc` memory limits on `dind`, and the workspace is mounted in the `golang` container.
7. The Jenkins log does not show the Docker Hub token, the kubeconfig or the EODHD key.
8. After a CI deploy, `make deploy` keeps the CI image, and the pod does not restart.
9. After a CI deploy, `kubectl apply --server-side -k deploy/ --dry-run=server` fails with a conflict on the image.

## Results

Done on 2027-01-02.

| # | Result |
| --- | --- |
| 1 | A push to `GP-6-ci-cd-pipeline` ran the Test stage only, and it passed. Build and push, Deploy and Smoke test were skipped. A failing test was not tried: a failed `sh` step fails a Jenkins build by default. |
| 2 | The merge of `c0e7aeb` to `main` ran all four stages. The first run failed at the Docker Hub login, because the token had expired. After a new token, the run passed. |
| 3 | `docker.io/rhoulihan/glidepath:c0e7aeb` has `linux/amd64` and `linux/arm64`. |
| 4 | The Deployment, the startup log and the page footer show `c0e7aeb`. The Smoke test logged "The live page shows version c0e7aeb". |
| 5 | Done on 2026-12-31, as recorded in that criterion. A test build through Jenkins on 2027-01-01 also authenticated as `glidepath-deployer`. |
| 6 | The build pod ran on `lib-nuc-01` with 4 CPU and 4 GiB on `dind` and `golang`, and the workspace was mounted in all four containers. |
| 7 | The Jenkins log masks the Docker Hub token and the kubeconfig path, and it contains no EODHD key. |
| 8 | After the CI deploy, `make deploy` applied the four objects, the image stayed `c0e7aeb`, and the pod did not restart. |
| 9 | After the CI deploy, `kubectl-set` alone owned the image field. `kubectl apply --server-side -k deploy/ --dry-run=server` with the git tag `c38c714` failed with a conflict on the image. |

The merge of `775d472` (GP-16) is the second pipeline run on `main`. It was still to run when this ticket closed.

## References

- [GP-4 Container image](GP-4-container-image-DONE.md)
- [GP-5 k3s manifests](GP-5-k3s-manifests-DONE.md)
- [GP-7 First deploy to the homelab](GP-7-first-deploy-DONE.md)
- [LLD: Container image and build](../LLD.md#container-image-and-build)
- [LLD: k3s manifests](../LLD.md#k3s-manifests)
- `home-lab`: `docs/jenkins/jenkins-prd.md` and `infra/roles/jenkins/files/values.yaml`
