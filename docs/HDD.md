# Glidepath HDD

16 Oct 2026 · @Rory

## Overview

Glidepath runs as one Go binary on the homelab k3s cluster. It serves server-rendered HTML to a browser on the LAN and stores all data in SQLite.

This document records the high-level design for the [Glidepath PRD](https://claude.ai/code/artifact/d0fa54d5-4159-4dbe-bbb9-818b753f589f). Lower-level choices, such as libraries, schemas and rollout settings, belong in a later design doc.

## Design goals

The design serves three goals in addition to the PRD's features.

- **Practise Go.** Most of the logic, including page rendering, runs in Go.
- **Run on the homelab.** The app fits the existing k3s cluster with little operational work.
- **Look polished.** The UI has a clean dashboard look with a modern feel. Heavy motion and rich client-side interaction are out of scope.

## Architecture

The app is one Go binary with four components. The domain component holds the spread and performance calculations as pure functions. It has no database or HTTP code, so the PRD's worked examples run as plain unit tests.

![Diagram: The domain stays pure; only the store touches SQLite (components · one binary, four parts)](chart-29b22bebf74855e6.png)

+ Glidepath binary
  + Web · Handlers, templates, htmx, static assets
  + Domain (highlighted) · Spread and performance as pure functions
  + Store · Reads and writes all tables
  + Price fetcher · Daily goroutine behind a source interface
+ Browser · on the LAN
+ EODHD · Free plan, end-of-day
+ SQLite file · On a persistent volume
+ Browser → Web: HTTP
+ Web → Domain
+ Web → Store
+ Price fetcher → Store
+ Price fetcher → EODHD
+ Store → SQLite file

The web layer calls the domain and the store. The fetcher writes prices to the store, and only the store touches the SQLite file.

## Front end

The server renders every page with Go templates, and htmx updates parts of a page without a full reload. The app has no separate REST API and no single-page app.

- **Templates.** Go's `html/template`, embedded in the binary with `embed`.
- **Partial updates.** htmx handles the spread result, inline edit and delete on the purchase log, and the warning when targets do not total 100%. The spread recalculates as the owner types the amount.
- **Styling.** Tailwind CSS, built with its standalone CLI so the build needs no Node. A Tailwind component set such as daisyUI supplies cards, stat blocks, tables and a dark theme.
- **Charts.** A JavaScript chart library, such as ECharts or Chart.js, draws the value-over-time chart (US6). The page embeds the series as JSON.
- **Optional.** Alpine.js for small client-side behaviour such as dropdowns and modals.

## Storage

All data lives in one SQLite file on a persistent volume. One user and a small data set make a database server unnecessary.

The file is backed up with the rest of the homelab. The driver, query layer and migration tool are low-level decisions.

## Price data

Daily closing prices come from the EODHD free plan. A goroutine inside the app fetches them.

- **Source.** The [EODHD free plan](https://eodhd.com/pricing) gives end-of-day prices for each ETF's Xetra listing. It allows 20 calls a day and one year of history. Glidepath needs one to five calls a day.
- **Interface.** The fetcher calls the source through one small interface. A change of provider touches one component only.
- **Schedule.** The goroutine runs once a day and fetches only dates not already stored.
- **Backfill.** The first run loads prices back to the first purchase in March 2026. It must run before March 2027, while that date is inside the one-year window. Stored prices do not depend on the window after that.
- **Failure.** A failed fetch leaves stored prices untouched, and the UI shows the date of the latest price.

## Deployment and access

Glidepath runs as one container on the homelab k3s cluster, with the SQLite file on a persistent volume.

- **Image.** One Go binary with templates and static assets embedded.
- **Replicas.** One. SQLite and the in-process fetcher both require a single instance.
- **Access.** LAN only in phase one. The network is the security boundary, so the app has no login.

## Future phases

- [ ] Remote access, for example through an auth proxy at the ingress or a VPN.
- [ ] CSV import of prices, as a manual fallback if the price API breaks.
