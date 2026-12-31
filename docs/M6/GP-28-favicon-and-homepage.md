# GP-28 Favicon and a card on the homelab homepage

| Field | Value |
| --- | --- |
| Milestone | M6, value over time |
| Status | Open |
| Branch | `GP-28-favicon-and-homepage` |
| Depends on | GP-7 |

## Goal

Give Glidepath its own icon in the browser tab, and a card with the same icon on `https://homepage.houli.eu`.

## Background

- The app has no favicon. The browser shows its default icon in the tab.
- Homepage discovers its cards from `gethomepage.dev/*` annotations on each Ingress (`ingress: true` in its `kubernetes.yaml`). The other apps use `enabled`, `name`, `description`, `group` and `icon`. So the card needs a change in `deploy/ingress.yaml` only.
- The `icon` annotation takes a URL. Homepage can then show the favicon that Glidepath serves.

## Scope

### Favicon

- Design the icon. Make it simple enough to read at 16 × 16 pixels.
- An SVG favicon, embedded in the binary under `internal/web/static/`, linked from `layout.html`.
- A PNG fallback, if a browser in use needs one, and an `apple-touch-icon`, if the app is opened from a phone home screen.
- The icon works on a light and a dark browser tab.

### Homepage card

- `gethomepage.dev/*` annotations on the Glidepath Ingress: enabled, name "Glidepath", a short description, a group, and the favicon URL as the icon.
- The group: the current groups are Media, Infra, CI/Ops and Off-Cluster. None fits a personal app. A new group, such as "Apps", also needs an entry in the `layout` of the homepage `settings.yaml`, in the infra repo.

## Open before start

1. The icon design.
2. The homepage group, and whether it needs a change in the infra repo.

## Out of scope

- A homepage widget with live figures, such as the current value.

## Acceptance criteria

1. `make check` passes.
2. The browser tab shows the Glidepath icon, in light and dark mode.
3. `https://homepage.houli.eu` shows a Glidepath card with the icon, in the chosen group, with a link to `https://glidepath.houli.eu`.

## References

- [GP-7 First deploy to the homelab](../M1/GP-7-first-deploy-DONE.md)
- [GP-20 Theme shades and a light or dark mode button](../M4/GP-20-theme-DONE.md)
