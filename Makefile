PODMAN ?= podman
PODMAN_FLAGS ?=
# Podman wird direkt ohne Docker-Socket angesprochen. Für Docker bzw. einen
# anderen Provider kann COMPOSE ausdrücklich überschrieben werden.
ifeq ($(notdir $(PODMAN)),podman)
COMPOSE ?= podman-compose --podman-path $(PODMAN) --podman-args "$(PODMAN_FLAGS)"
else
COMPOSE ?= $(PODMAN) $(PODMAN_FLAGS) compose
endif

PENPOT_DIR := $(CURDIR)/penpot
PENPOT_ENV := $(PENPOT_DIR)/.env
PENPOT_PROJECT := gewerk-penpot
PENPOT_COMPOSE = $(COMPOSE) --parallel 1 --project-name $(PENPOT_PROJECT) --env-file $(PENPOT_ENV) -f $(PENPOT_DIR)/compose.yaml
PENPOT_COMPOSE_NO_ENV = $(COMPOSE) --parallel 1 --project-name $(PENPOT_PROJECT) -f $(PENPOT_DIR)/compose.yaml
# Down und Logs brauchen kein echtes Secret. Fehlt .env, wird nur die
# Interpolation erfüllt, statt ein neues Secret zu erzeugen oder den Stack
# fälschlich als nicht vorhanden zu melden.
PENPOT_OPTIONAL_COMPOSE = $(if $(wildcard $(PENPOT_ENV)),$(PENPOT_COMPOSE),PENPOT_SECRET_KEY=nur-fuer-compose-ohne-start $(PENPOT_COMPOSE_NO_ENV))
PENPOT_URL := http://127.0.0.1:9001
STORYBOOK_URL := http://127.0.0.1:6006
STORYBOOK_CONTAINER := gewerk-storybook

.DEFAULT_GOAL := help
.PHONY: help design-up design-down design-status penpot-init penpot-up penpot-down penpot-logs storybook-up storybook-down storybook-logs

help:
	@printf '%s\n' \
	  'make design-up      Penpot (9001) und Storybook (6006) lokal starten' \
	  'make design-status  Erreichbarkeit beider Werkzeuge prüfen' \
	  'make design-down    Projekt-Container stoppen, Penpot-Volumes behalten' \
	  'make penpot-logs    Penpot-Logs folgen' \
	  'make storybook-logs Storybook-Container-Logs folgen'

design-up:
	@make --no-print-directory penpot-up
	@make --no-print-directory storybook-up
	@printf '\n%s\n' \
	  'Design-Werkbank gestartet; die Dienste können noch initialisieren.' \
	  'Penpot:    $(PENPOT_URL)' \
	  'Storybook: $(STORYBOOK_URL)' \
	  'Status:    make design-status' \
	  'Migration: penpot/README.md'

design-down:
	@make --no-print-directory storybook-down
	@make --no-print-directory penpot-down
	@printf '%s\n' 'Projekt-Container gestoppt; Penpot-Volumes bleiben erhalten.' \
	  'Manuell gestartete Storybook-Prozesse werden nicht beendet.'

design-status:
	@printf 'Penpot:    '; \
	if curl -fsS --max-time 3 -o /dev/null '$(PENPOT_URL)/' 2>/dev/null; then \
	  printf 'erreichbar unter %s\n' '$(PENPOT_URL)'; \
	else \
	  printf 'noch nicht erreichbar unter %s\n' '$(PENPOT_URL)'; \
	fi
	@printf 'Storybook: '; \
	if curl -fsS --max-time 3 '$(STORYBOOK_URL)/index.json' 2>/dev/null | grep -q '"entries"'; then \
	  printf 'erreichbar unter %s\n' '$(STORYBOOK_URL)'; \
	else \
	  printf 'noch nicht erreichbar unter %s\n' '$(STORYBOOK_URL)'; \
	fi

$(PENPOT_ENV): $(PENPOT_DIR)/.env.example
	@if [ ! -f "$@" ]; then \
	  umask 077 && \
	  secret="$$(python3 -c 'import secrets; print(secrets.token_urlsafe(64))')" && \
	  sed "s|^PENPOT_SECRET_KEY=.*$$|PENPOT_SECRET_KEY=$$secret|" "$<" > "$@.tmp" && \
	  chmod 600 "$@.tmp" && \
	  mv "$@.tmp" "$@" && \
	  printf 'Penpot-Konfiguration mit neuem Secret erzeugt: %s\n' "$@"; \
	fi

penpot-init: $(PENPOT_ENV)
	@printf 'Penpot-Konfiguration: %s\n' '$(PENPOT_ENV)'

penpot-up: $(PENPOT_ENV)
	$(PENPOT_COMPOSE) up -d
	@printf 'Penpot-Start angestoßen: %s\n' '$(PENPOT_URL)'

penpot-down:
	$(PENPOT_OPTIONAL_COMPOSE) down

penpot-logs:
	$(PENPOT_OPTIONAL_COMPOSE) logs -f

storybook-up:
	@set -eu; \
	status=''; \
	if names="$$($(PODMAN) $(PODMAN_FLAGS) ps -a --format '{{.Names}}')"; then :; else \
	  rc=$$?; printf '%s\n' 'Containerstatus konnte nicht gelesen werden.' >&2; exit $$rc; \
	fi; \
	if printf '%s\n' "$$names" | grep -qx '$(STORYBOOK_CONTAINER)'; then \
	  if status="$$($(PODMAN) $(PODMAN_FLAGS) inspect --format '{{.State.Status}}' '$(STORYBOOK_CONTAINER)')"; then :; else \
	    rc=$$?; printf '%s\n' 'Storybook-Containerstatus konnte nicht gelesen werden.' >&2; exit $$rc; \
	  fi; \
	fi; \
	if [ "$$status" = 'running' ]; then \
	  printf 'Storybook-Container läuft bereits (bereit oder initialisierend): %s\n' '$(STORYBOOK_URL)'; \
	elif curl -fsS --max-time 2 '$(STORYBOOK_URL)/index.json' 2>/dev/null | grep -q '"entries"'; then \
	  printf 'Storybook läuft bereits: %s\n' '$(STORYBOOK_URL)'; \
	elif [ -n "$$status" ]; then \
	  case "$$status" in \
	    paused) $(PODMAN) $(PODMAN_FLAGS) unpause '$(STORYBOOK_CONTAINER)';; \
	    *) $(PODMAN) $(PODMAN_FLAGS) start '$(STORYBOOK_CONTAINER)';; \
	  esac; \
	  printf 'Vorhandenen Storybook-Container gestartet (%s).\n' "$$status"; \
	else \
	  make --no-print-directory -C storybook PODMAN='$(PODMAN)' PODMAN_FLAGS='$(PODMAN_FLAGS)' CONTAINER='$(STORYBOOK_CONTAINER)' run-dev-detached; \
	fi

storybook-down:
	@make --no-print-directory -C storybook PODMAN='$(PODMAN)' PODMAN_FLAGS='$(PODMAN_FLAGS)' CONTAINER='$(STORYBOOK_CONTAINER)' stop-if-running

storybook-logs:
	$(PODMAN) $(PODMAN_FLAGS) logs -f $(STORYBOOK_CONTAINER)
