# GP-16 Live data entry and restore test

| Field | Value |
| --- | --- |
| Milestone | M3, data entry |
| Status | Open |
| Branch | `GP-16-live-data-entry` |
| Depends on | GP-7, GP-17 |

## Goal

Put the real holdings into the live app on the cluster, so the fetcher backfills prices to March 2026 before the EODHD free plan loses them in March 2027. Then prove that a Longhorn backup restores a working database.

This ticket needs access to the homelab network. Finish it by 1 February 2027, the M3 target date in the LLD.

## Steps

### Deploy

GP-7 deployed the image `c38c714`, which holds all the app code up to GP-24. No new deploy is necessary.

### Data entry

1. Add the categories with their real targets.
2. Add the ETFs with their Xetra tickers, and set the default ETF of each category.
3. Add the existing holdings as opening purchases, with the dates and prices from the DEGIRO confirmations.

### Backfill

The fetcher does the backfill at its next run, at 22:00 or at the next pod start. To start it at once:

```
kubectl -n glidepath rollout restart deployment/glidepath
```

The backfill uses 1 EODHD call for each ETF.

### Restore test

1. In Longhorn, restore the latest backup of the Glidepath volume to a new volume.
2. Create a PVC for it, and start a temporary pod with the Glidepath image on that PVC, with no EODHD key.
3. Open it with `kubectl port-forward`, and check that the purchases are there.
4. Delete the temporary pod, the PVC and the volume.

## Out of scope

- The spread, performance and chart pages. M4 to M6 add them.

## Acceptance criteria

1. The live app shows all categories, ETFs and opening purchases.
2. The fetcher log shows a `fetched` line for each ETF, with `from` equal to the date of its first purchase.
3. The price status card shows a latest close for each ETF and no errors.
4. After `kubectl -n glidepath delete pod -l app.kubernetes.io/name=glidepath`, the new pod shows the same categories, ETFs and purchases.
5. The Glidepath volume appears in the Longhorn backups after the next scheduled run at 01:00.
6. The restore test shows the same purchases as the live app.
7. The LLD to-do "To verify" item for the backup is marked done.

## References

- [GP-7 First deploy to the homelab](../M1/GP-7-first-deploy-DONE.md)
- [GP-17 Check the ticker with EODHD](GP-17-ticker-check-DONE.md)
- [LLD: Price fetcher](../LLD.md#price-fetcher)
- [LLD: Backup](../LLD.md#backup)
- [LLD to-do: Constraints to keep in view](../LLD-todo.md#constraints-to-keep-in-view)
