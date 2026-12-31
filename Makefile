.PHONY: test check test-live build css tailwind dev vendor image image-local deploy clean

# Local settings, such as GLIDEPATH_EODHD_API_KEY. Git ignores .env; see
# .env.example. Each NAME=value line becomes an exported variable.
ifneq (,$(wildcard .env))
include .env
export $(shell sed -n 's/^\([A-Za-z_][A-Za-z0-9_]*\)=.*/\1/p' .env)
endif

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

# The image name. A move to another registry changes this line only.
IMAGE     ?= docker.io/rhoulihan/glidepath
PLATFORMS ?= linux/amd64,linux/arm64

# Pinned front-end tool and library versions.
TAILWIND_VERSION := v4.3.5
DAISYUI_VERSION  := v5.8.3
HTMX_VERSION     := 2.0.11

# The Tailwind standalone CLI for this machine. In the Docker build stage,
# this is the build platform, not the target platform.
UNAME_S := $(shell uname -s)
UNAME_M := $(shell uname -m)
ifeq ($(UNAME_S),Darwin)
  TAILWIND_OS := macos
else
  TAILWIND_OS := linux
endif
ifneq (,$(filter $(UNAME_M),arm64 aarch64))
  TAILWIND_ARCH := arm64
else
  TAILWIND_ARCH := x64
endif
TAILWIND := bin/tailwindcss-$(TAILWIND_VERSION)

CSS_IN  := web/styles/input.css
CSS_OUT := internal/web/static/app.css
TEMPLATES := $(wildcard internal/web/templates/*.html)

# Fast tests for use during development.
test: $(CSS_OUT)
	go test ./...

# Full check before a commit.
check: $(CSS_OUT)
	go vet ./...
	go test -race ./...

# Calls the real EODHD API one time (1 of 20 daily calls on the free plan).
# UPDATE=1 saves the response as the test fixture.
test-live:
	EODHD_LIVE=1 go test -count=1 -run TestEODHDLive -v ./internal/prices $(if $(UPDATE),-args -update)

build: $(CSS_OUT)
	go build -ldflags "-X main.version=$(VERSION)" -o bin/glidepath ./cmd/glidepath

css: $(CSS_OUT)

tailwind: $(TAILWIND)

$(CSS_OUT): $(TAILWIND) $(CSS_IN) web/styles/daisyui.mjs web/styles/daisyui-theme.mjs $(TEMPLATES) internal/web/static/confirm.js
	$(TAILWIND) -i $(CSS_IN) -o $@ --minify

$(TAILWIND):
	mkdir -p bin
	curl -fsSL -o $@ https://github.com/tailwindlabs/tailwindcss/releases/download/$(TAILWIND_VERSION)/tailwindcss-$(TAILWIND_OS)-$(TAILWIND_ARCH)
	chmod +x $@

# Runs Tailwind in watch mode and the app together. The CSS and templates
# are embedded in the binary, so restart the app (Ctrl+C, make dev) to see
# a change.
dev: $(CSS_OUT)
	mkdir -p tmp
	trap 'kill 0' EXIT; \
	$(TAILWIND) -i $(CSS_IN) -o $(CSS_OUT) --watch=always & \
	GLIDEPATH_DB_PATH=tmp/glidepath.db go run -ldflags "-X main.version=$(VERSION)" ./cmd/glidepath

# Downloads the pinned daisyUI and htmx files. Run it only to change a
# version; the files are committed.
vendor:
	curl -fsSL -o web/styles/daisyui.mjs https://github.com/saadeghi/daisyui/releases/download/$(DAISYUI_VERSION)/daisyui.mjs
	curl -fsSL -o web/styles/daisyui-theme.mjs https://github.com/saadeghi/daisyui/releases/download/$(DAISYUI_VERSION)/daisyui-theme.mjs
	curl -fsSL -o internal/web/static/htmx.min.js https://unpkg.com/htmx.org@$(HTMX_VERSION)/dist/htmx.min.js

# Builds both platforms and pushes them to the registry. A dirty working
# tree would give a version that matches no commit, so it is refused.
image:
	@case "$(VERSION)" in *dirty*) echo "Commit your changes first: version $(VERSION) is dirty." >&2; exit 1;; esac
	docker buildx build --platform $(PLATFORMS) --build-arg VERSION=$(VERSION) \
		-t $(IMAGE):$(VERSION) --push .

# Builds for this machine only and loads the image into the local Docker,
# for a test with docker run. It pushes nothing.
image-local:
	docker buildx build --build-arg VERSION=$(VERSION) -t glidepath:$(VERSION) --load .

deploy:
	@live=$$(kubectl -n glidepath get deployment glidepath \
		-o jsonpath='{.spec.template.spec.containers[?(@.name=="glidepath")].image}') || exit 1; \
	case "$$live" in \
		$(IMAGE):*) ;; \
		*) echo "The live image '$$live' is not $(IMAGE):<tag>. Deploy refused." >&2; exit 1;; \
	esac; \
	mkdir -p tmp && tmp=$$(mktemp -d tmp/deploy.XXXXXX) && trap 'rm -rf "$$tmp"' EXIT && \
	printf '%s\n' \
		'apiVersion: kustomize.config.k8s.io/v1beta1' \
		'kind: Kustomization' \
		'resources:' \
		'  - ../../deploy' \
		'images:' \
		'  - name: $(IMAGE)' \
		"    newTag: $${live##*:}" > "$$tmp/kustomization.yaml" && \
	echo "Deploying the manifests with the live image $$live" && \
	kubectl apply --server-side --field-manager=glidepath-make-deploy -k "$$tmp" $(if $(DRY_RUN),--dry-run=server)

clean:
	rm -rf bin $(CSS_OUT)
