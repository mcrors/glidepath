# GP-16 Live data entry and restore test

| Field | Value |
| --- | --- |
| Milestone | M3, data entry |
| Status | Done |
| Branch | `GP-16-live-data-entry` |
| Depends on | GP-7, GP-17 |

## Goal

Put the real holdings into the live app on the cluster, so the fetcher backfills prices to the first purchase before the EODHD free plan loses them. The first purchase is dated 17 April 2026, so the deadline was April 2027. Then prove that a Longhorn backup restores a working database.

This ticket needs access to the homelab network. Finish it by 1 February 2027, the M3 target date in the LLD.

## Steps

### Deploy

GP-7 deployed the image `c38c714`, which holds all the app code up to GP-24. No new deploy is necessary.

### Data entry

1. Add the categories with their real targets.
2. Add the ETFs with their Xetra tickers, and set the default ETF of each category.
3. Add the existing holdings as opening purchases, with the dates and prices from the DEGIRO confirmations.

### Backfill

The fetcher does the backfill at its next run, at 22:00 or at the next pod start. To start it at once, press "Refetch prices" on the ETF (GP-24), or restart the pod:

```
kubectl -n glidepath rollout restart deployment/glidepath
```

The backfill uses 1 EODHD call for each ETF that needs it. The ticker check of GP-17 already stores the last 14 days, so an ETF with no purchase older than that needs no backfill.

### Restore test

1. In Longhorn, restore the latest backup of the Glidepath volume to a new volume.
2. Create a PVC for it, and start a temporary pod with the Glidepath image on that PVC, with no EODHD key.
3. Open it with `kubectl port-forward`, and check that the purchases are there.
4. Delete the temporary pod, the PVC and the volume.

## Out of scope

- The spread, performance and chart pages. M4 to M6 add them.

## Acceptance criteria

1. The live app shows all categories, ETFs and opening purchases.
2. The fetcher log shows a `fetched` line for each ETF with a purchase older than its stored prices, with `from` equal to the date of its first purchase.
3. The price status card shows a latest close for each ETF and no errors.
4. After `kubectl -n glidepath delete pod -l app.kubernetes.io/name=glidepath`, the new pod shows the same categories, ETFs and purchases.
5. The Glidepath volume appears in the Longhorn backups after the next scheduled run at 01:00.
6. The restore test shows the same purchases as the live app.
7. The LLD to-do "To verify" item for the backup is marked done.

## Results

Done on 2026-12-31 and 2027-01-02.

| # | Result |
| --- | --- |
| 1 | The live app shows the categories, the four ETFs and the purchases. |
| 2 | VWCE, first purchase 2026-04-17: `fetched` from 2026-04-17 to 2026-12-30, 173 prices. IUSN, first purchase 2026-12-29, was inside the 14 days that the ticker check stored. VECA and VGEA have no purchases. |
| 3 | All four ETFs show a latest close of 2026-12-30, with no errors. |
| 4 | After a pod delete, the new pod shows the same data. |
| 5 | The volume is in the Longhorn backups. The first two backups, on 2027-01-01 and 2027-01-02, completed but Longhorn could not see them for a restore. The mergerfs pool on the NAS did not update the parent folder of a new volume folder, so the NFS client on the backup target owner kept an old listing. The infra project fixed mergerfs, and Longhorn then found the volume. |
| 6 | `backup-b221ac56c0454576` restored to a temporary volume. The app started on it with no EODHD key. Its categories, ETFs, purchases and latest closes match the live app. The temporary namespace, volume and Longhorn volume are deleted. |
| 7 | The LLD to-do backup item is marked done. |

The temporary pod needs the medium-node affinity of the live app. A node without the Longhorn CSI driver, such as `lib-potato-04`, cannot attach the volume.

## References

- [GP-7 First deploy to the homelab](../M1/GP-7-first-deploy-DONE.md)
- [GP-17 Check the ticker with EODHD](GP-17-ticker-check-DONE.md)
- [LLD: Price fetcher](../LLD.md#price-fetcher)
- [LLD: Backup](../LLD.md#backup)
- [LLD to-do: Constraints to keep in view](../LLD-todo.md#constraints-to-keep-in-view)
