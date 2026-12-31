# GP-7 First deploy to the homelab

| Field | Value |
| --- | --- |
| Milestone | M1, walking skeleton on k3s |
| Status | Done |
| Branch | `GP-7-first-deploy` |
| Depends on | GP-5 |

## Goal

Deploy the app to the homelab cluster at `https://glidepath.houli.eu`, with a Longhorn volume and a valid certificate. After this ticket, each later milestone is only a new image and a new deploy.

The first deploy uses the image of M5 and GP-24, `c38c714`. The M1 image `8fbea20` is skipped, because a deploy of the empty app and a second deploy at once prove nothing more.

This ticket needs access to the homelab network.

## Steps

1. Compare `deploy/ingress.yaml` with the Ingress of `homepage.houli.eu`. Done on 2026-12-31: Traefik serves the `houli-eu-wildcard` certificate as the default of its TLS store, and the `homepage` Ingress has `tls.hosts` with no `secretName`. `deploy/ingress.yaml` already matches.
2. Create the DNS record for `glidepath.houli.eu` to `192.168.1.250`, the Traefik address. Pi-hole has one record for each host, and the infra repo manages them.
3. Create the namespace:
   ```
   kubectl apply -f deploy/namespace.yaml
   ```
4. Create the Secret. Without it, the app runs with price fetch off.
   ```
   printf 'EODHD key: '; read -rs KEY; echo; printf %s "$KEY" | kubectl -n glidepath create secret generic glidepath-eodhd --from-file=api-key=/dev/stdin; unset KEY
   ```
5. Apply the app:
   ```
   kubectl apply -k deploy/
   kubectl -n glidepath rollout status deployment/glidepath --timeout=120s
   ```

## Out of scope

- The Longhorn restore test. The database is empty in M1, so a restore proves little. The restore test moves to the end of M3, when the database holds the purchases.
- The data entry and the backfill. GP-16 does them.
- A cordon test that moves the pod to another node. Other apps on the cluster already show that Longhorn volumes move between nodes.
- An HTTP to HTTPS redirect. The other `houli.eu` apps do not redirect, so the redirect is an infra change for all apps.

## Acceptance criteria

1. The pod becomes ready.
2. `https://glidepath.houli.eu` shows the dashboard with a valid certificate and no browser warning.
3. After `kubectl -n glidepath delete pod -l app.kubernetes.io/name=glidepath`, the new pod starts on the same volume. The log shows no migration error. The database is empty, so GP-16 checks that the data survives a pod delete.
4. The pod log shows the version `c38c714` at startup.

GP-16 checks that the Glidepath volume appears in the Longhorn backups, before its restore test.

## References

- [GP-5 k3s manifests](GP-5-k3s-manifests-DONE.md)
- [LLD: k3s manifests](../LLD.md#k3s-manifests)
- [LLD: Backup](../LLD.md#backup)
- [LLD: TLS](../LLD.md#tls)
- [LLD to-do: To verify during the build](../LLD-todo.md#to-verify-during-the-build)
