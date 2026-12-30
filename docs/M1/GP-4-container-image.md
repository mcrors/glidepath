# GP-4 Container image

| Field | Value |
| --- | --- |
| Milestone | M1, walking skeleton on k3s |
| Status | Code merged, checks not run |
| Branch | `GP-4-container-image` |
| Depends on | GP-3 |

## Goal

Build a small multi-platform image of the app and push it to Docker Hub.

## Scope

- `Dockerfile` with two stages, as in the LLD:
  1. The build stage uses `golang:1.27` with a pinned digest and `--platform=$BUILDPLATFORM`. It runs `make css`, then a `CGO_ENABLED=0` cross-compile for `$TARGETARCH`.
  2. The run stage uses `gcr.io/distroless/static-debian12:nonroot` with a pinned digest. It copies the binary only.
- `.dockerignore` that leaves out `.git/`, `bin/`, `tmp/` and `*.db`.
- `make image`:
  1. Sets `VERSION` from `git describe --tags --always --dirty`.
  2. Runs `docker buildx build --platform linux/amd64,linux/arm64`.
  3. Pushes `docker.io/rhoulihan/glidepath:$VERSION`.
- `IMAGE` in the `Makefile` holds the image name, so a later move to a registry in the cluster changes one line.

## Out of scope

- A CI pipeline. `make image` runs on a laptop.
- The `latest` tag. The manifests always use a version tag.

## Acceptance criteria

1. `make image` builds both platforms and pushes them.
2. `docker buildx imagetools inspect` shows `linux/amd64` and `linux/arm64` in the manifest.
3. The image is about 20 MB or less.
4. `docker run -p 8080:8080 -v glidepath-test:/data <image>` starts, and `/healthz` returns `200`.
5. `docker inspect` shows the user `nonroot`, which is UID 65532. The image has no shell.
6. The page footer shows the same version as the image tag.
7. The app logs show no `api_token` value when the key is set.

## Remaining

The code is merged. Docker was not running at the time, so no acceptance criterion is checked yet. With Docker running:

1. Run `make image-local` and check criteria 3 to 7 with `docker run`.
2. Run `make image` on a clean commit and check criteria 1 and 2.
3. Then set the status to `Done` and rename this file to `-DONE.md`.

## References

- [LLD: Container image and build](../LLD.md#container-image-and-build)
- [LLD: Configuration and secrets](../LLD.md#configuration-and-secrets)
