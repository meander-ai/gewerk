PODMAN ?= podman
PODMAN_FLAGS ?=
IMAGE ?= gewerk-storybook:dev
BASE_IMAGE ?= docker.io/library/node:22.24.0-bookworm-slim
CONTAINER ?= gewerk-storybook
ROOT := $(abspath $(CURDIR)/..)
WORKDIR := /workspace/storybook
MOUNTS = -v $(ROOT):/workspace -v gewerk-storybook-node_modules:/workspace/storybook/node_modules

.PHONY: build run run-dev run-dev-detached stop stop-if-running clean

# Das Repo-Root ist der Kontext, damit das Image dieselben UI-Styles wie die
# Go-Anwendung verwenden kann. Die Dockerfile kopiert gezielt nur Dev-Dateien.
build:
	$(PODMAN) $(PODMAN_FLAGS) build -f $(CURDIR)/Dockerfile -t $(IMAGE) $(ROOT)

run:
	$(PODMAN) $(PODMAN_FLAGS) run --rm --name $(CONTAINER) -p 127.0.0.1:6006:6006 $(MOUNTS) -w $(WORKDIR) $(IMAGE) sh -c 'npm ci --no-audit --no-fund && npm run dev -- --host 0.0.0.0'

# Fallback ohne Buildah: direktes Node-Image, Host-Netz nur auf Loopback.
run-dev:
	$(PODMAN) $(PODMAN_FLAGS) run --rm --network=host --name $(CONTAINER) $(MOUNTS) -w $(WORKDIR) $(BASE_IMAGE) sh -c 'npm ci --no-audit --no-fund && npm run dev -- --host 127.0.0.1'

# Hintergrundvariante für die gemeinsamen Root-Targets; Mounts und npm-Volume
# entsprechen run-dev.
run-dev-detached:
	$(PODMAN) $(PODMAN_FLAGS) run -d --rm --network=host --name $(CONTAINER) $(MOUNTS) -w $(WORKDIR) $(BASE_IMAGE) sh -c 'npm ci --no-audit --no-fund && npm run dev -- --host 127.0.0.1'

stop-if-running:
	@set -eu; \
	if names="$$($(PODMAN) $(PODMAN_FLAGS) ps -a --format '{{.Names}}')"; then :; else \
	  rc=$$?; printf '%s\n' 'Containerstatus konnte nicht gelesen werden.' >&2; exit $$rc; \
	fi; \
	if printf '%s\n' "$$names" | grep -qx '$(CONTAINER)'; then \
	  $(PODMAN) $(PODMAN_FLAGS) stop $(CONTAINER); \
	fi

stop:
	$(PODMAN) $(PODMAN_FLAGS) stop $(CONTAINER)

clean:
	$(PODMAN) $(PODMAN_FLAGS) rm -f $(CONTAINER) || true
	$(PODMAN) $(PODMAN_FLAGS) volume rm gewerk-storybook-node_modules || true
