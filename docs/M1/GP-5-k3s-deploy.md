# GP-5 k3s manifests and first deploy

| Field | Value |
| --- | --- |
| Milestone | M1, walking skeleton on k3s |
| Status | Open |
| Branch | `GP-5-k3s-deploy` |
| Depends on | GP-4 |

## Goal

Deploy the empty app to the homelab cluster at `https://glidepath.houli.eu`, with a Longhorn volume and a valid certificate. After this ticket, each later milestone is only a new image and a new deploy.

## Scope

### Manifests in `deploy/`

| File | Content |
| --- | --- |
| `kustomization.yaml` | Lists the files below. The `images:` section sets the image name and tag. |
| `namespace.yaml` | Namespace `glidepath`. |
| `pvc.yaml` | 1 Gi, `ReadWriteOnce`, storage class `longhorn`. |
| `deployment.yaml` | See the list below. |
| `service.yaml` | `ClusterIP`, port 80 to 8080. |
| `ingress.yaml` | Host `glidepath.houli.eu`. The TLS setup copies the Ingress or IngressRoute of `homepage.houli.eu` or `grafana.houli.eu`. |

The Deployment has these settings:

- 1 replica, strategy `Recreate`.
- `securityContext`: `runAsNonRoot: true`, `runAsUser: 65532`, `fsGroup: 65532`, `readOnlyRootFilesystem: true`.
- The volume is mounted at `/data`.
- An `emptyDir` is mounted at `/tmp`. The root file system is read-only, and SQLite can write temp files there.
- `GLIDEPATH_EODHD_API_KEY` comes from the Secret `glidepath-eodhd`, key `api-key`, with `optional: true`. The app then starts before the Secret exists.
- Liveness and readiness probes on `/healthz`.
- Requests of 50m CPU and 64 Mi memory. Limits of 500m CPU and 256 Mi memory.

### Steps outside git

1. Create the DNS record for `glidepath.houli.eu` in the same way as for `homepage.houli.eu`.
2. Create the Secret by hand:
   ```
   kubectl -n glidepath create secret generic glidepath-eodhd --from-literal=api-key=...
   ```

## Out of scope

- The Longhorn restore test. The database is empty in M1, so a restore proves little. The restore test moves to the end of M3, when the database holds the purchases.

## Acceptance criteria

1. `kubectl apply -k deploy/` succeeds, and the pod becomes ready.
2. `https://glidepath.houli.eu` shows the dashboard with a valid certificate and no browser warning.
3. `http://glidepath.houli.eu` redirects to HTTPS, if the other `houli.eu` apps do this.
4. After `kubectl -n glidepath delete pod <pod>`, the new pod starts and uses the same database file. The log shows that the migration runner applies nothing.
5. A cordon of the node and a delete of the pod move the pod to another node, and the pod starts with the same volume. Uncordon the node after the test.
6. The Glidepath volume appears in the Longhorn backups after the next scheduled run.
7. The pod log shows the image version at startup.

## References

- [LLD: k3s manifests](../LLD.md#k3s-manifests)
- [LLD: Backup](../LLD.md#backup)
- [LLD: TLS](../LLD.md#tls)
- [LLD: Configuration and secrets](../LLD.md#configuration-and-secrets)
- [LLD to-do: To verify during the build](../LLD-todo.md#to-verify-during-the-build)
