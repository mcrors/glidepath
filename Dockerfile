# Stage 1: build. It runs on the platform of the build machine and
# cross-compiles for the target platform. The SQLite driver needs no cgo.
FROM --platform=$BUILDPLATFORM golang:1.27@sha256:3e9fdd830830e9c6005d172aefd8a14aa1fd193c9975c6cb244b7810173f6d1a AS build
ARG TARGETOS TARGETARCH
ARG VERSION=dev
WORKDIR /src

# Each of these layers changes less often than the next, so a code change
# reuses the cached modules and the Tailwind binary.
COPY go.mod go.sum ./
RUN go mod download
COPY Makefile ./
RUN make tailwind

COPY . .
RUN make css
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -ldflags="-s -w -X main.version=$VERSION" \
    -o /out/glidepath ./cmd/glidepath
# An empty /data for the run stage. distroless has no shell to make it.
RUN mkdir /out/data

# Stage 2: run. No shell and no package manager. It contains the CA
# certificates that the HTTPS call to EODHD needs.
FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab
COPY --from=build /out/glidepath /glidepath
# /data belongs to nonroot, so a new Docker volume mounted there is
# writable. In k3s, fsGroup does the same.
COPY --from=build --chown=nonroot:nonroot /out/data /data
USER nonroot
EXPOSE 8080
ENTRYPOINT ["/glidepath"]
