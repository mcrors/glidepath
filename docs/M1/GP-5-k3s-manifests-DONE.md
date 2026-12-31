# GP-5 k3s manifests

| Field | Value |
| --- | --- |
| Milestone | M1, walking skeleton on k3s |
| Status | Done |
| Branch | `GP-5-k3s-manifests` |
| Depends on | GP-4 |

## Goal

Write the Kubernetes manifests for Glidepath and check them without a cluster. GP-7 applies them to the homelab cluster.

## Scope

### Manifests in `deploy/`

| File | Content |
| --- | --- |
| `kustomization.yaml` | Namespace `glidepath`, the label `app.kubernetes.io/name: glidepath` on all resources and selectors, and the image `docker.io/rhoulihan/glidepath:8fbea20` in the `images:` section. |
| `namespace.yaml` | Namespace `glidepath`. Not in `kustomization.yaml`. You apply it one time by hand, so the CI pipeline in GP-6 needs no cluster-wide rights. |
| `pvc.yaml` | `glidepath-data`, 1 Gi, `ReadWriteOnce`, storage class `longhorn`. |
| `deployment.yaml` | See the list below. |
| `service.yaml` | `ClusterIP`, port 80 to the named port `http`. |
| `ingress.yaml` | Traefik, entry point `websecure`, host `glidepath.houli.eu`, a `tls:` section with no `secretName`. |

The Deployment has these settings:

- 1 replica, strategy `Recreate`.
- Pod `securityContext`: `runAsNonRoot`, UID and GID 65532, `fsGroup: 65532`, seccomp `RuntimeDefault`.
- Container `securityContext`: no privilege escalation, read-only root file system, all capabilities dropped.
- The PVC is mounted at `/data`. An `emptyDir` is mounted at `/tmp`.
- `GLIDEPATH_EODHD_API_KEY` comes from the Secret `glidepath-eodhd`, key `api-key`, with `optional: true`.
- Readiness probe on `/healthz` every 5 seconds. Liveness probe on `/healthz` every 10 seconds, 3 failures.
- Requests of 50m CPU and 64 Mi memory. Limits of 500m CPU and 256 Mi memory.
- `terminationGracePeriodSeconds: 15`, because the app stops within 10 seconds.
- `automountServiceAccountToken: false`, because the app does not call the Kubernetes API.

### TLS

The exact TLS setup of the homelab is not known here. The Ingress has a `tls:` section with no `secretName`, so Traefik uses its default certificate. A comment in `ingress.yaml` says to compare it with the Ingress of `homepage.houli.eu` or `grafana.houli.eu`. GP-7 does that check.

## Out of scope

- The apply to the cluster, DNS, the Secret and all checks on the cluster. GP-7 does them.

## Acceptance criteria

1. `kubectl kustomize deploy` renders the Service, the PVC, the Deployment and the Ingress, all in the namespace `glidepath`.
2. The rendered Deployment has a selector and pod labels with `app.kubernetes.io/name: glidepath`, and the image `docker.io/rhoulihan/glidepath:8fbea20`.
3. `kubeconform -strict` accepts the rendered output and `namespace.yaml` for Kubernetes 1.30.

## References

- [LLD: k3s manifests](../LLD.md#k3s-manifests)
- [LLD: TLS](../LLD.md#tls)
- [LLD: Configuration and secrets](../LLD.md#configuration-and-secrets)
- [GP-7 First deploy to the homelab](GP-7-first-deploy-DONE.md)
