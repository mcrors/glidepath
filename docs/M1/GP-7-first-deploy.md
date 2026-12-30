# GP-7 First deploy to the homelab

| Field | Value |
| --- | --- |
| Milestone | M1, walking skeleton on k3s |
| Status | Open |
| Branch | `GP-7-first-deploy` |
| Depends on | GP-5 |

## Goal

Deploy the empty app to the homelab cluster at `https://glidepath.houli.eu`, with a Longhorn volume and a valid certificate. After this ticket, each later milestone is only a new image and a new deploy.

This ticket needs access to the homelab network.

## Steps

1. Compare `deploy/ingress.yaml` with the Ingress or IngressRoute of `homepage.houli.eu` or `grafana.houli.eu`. Copy their TLS annotations, `secretName` or entry points if they differ. Commit any change on this branch.
2. Create the DNS record for `glidepath.houli.eu` in the same way as for `homepage.houli.eu`.
3. Create the namespace:
   ```
   kubectl apply -f deploy/namespace.yaml
   ```
4. Create the Secret. Without it, the app runs with price fetch off.
   ```
   kubectl -n glidepath create secret generic glidepath-eodhd --from-literal=api-key=...
   ```
5. Apply the app:
   ```
   kubectl apply -k deploy/
   kubectl -n glidepath rollout status deployment/glidepath --timeout=120s
   ```

## Out of scope

- The Longhorn restore test. The database is empty in M1, so a restore proves little. The restore test moves to the end of M3, when the database holds the purchases.
- The EODHD fetch. M2 adds the fetcher.

## Acceptance criteria

1. The pod becomes ready.
2. `https://glidepath.houli.eu` shows the dashboard with a valid certificate and no browser warning.
3. `http://glidepath.houli.eu` redirects to HTTPS, if the other `houli.eu` apps do this.
4. After `kubectl -n glidepath delete pod -l app.kubernetes.io/name=glidepath`, the new pod starts and uses the same database file. The log shows no migration error.
5. A cordon of the node and a delete of the pod move the pod to another node, and the pod starts with the same volume. Uncordon the node after the test.
6. The Glidepath volume appears in the Longhorn backups after the next scheduled run.
7. The pod log shows the version `8fbea20` at startup.

## References

- [GP-5 k3s manifests](GP-5-k3s-manifests-DONE.md)
- [LLD: k3s manifests](../LLD.md#k3s-manifests)
- [LLD: Backup](../LLD.md#backup)
- [LLD: TLS](../LLD.md#tls)
- [LLD to-do: To verify during the build](../LLD-todo.md#to-verify-during-the-build)
