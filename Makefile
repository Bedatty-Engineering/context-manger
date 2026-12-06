GO ?= go
BUILD_DIR ?= dist
DEV_INSTALL_DIR ?= $(HOME)/.local/bin
DEV_DATA_DIR ?= $(HOME)/.local/share/ctx

.PHONY: build build-dev dev help

help:
	@printf '%s\n' 'Targets:' '  make build      Build the regular ctx binary in $(BUILD_DIR)/ctx' '  make build-dev  Build a local development binary in $(BUILD_DIR)/ctx-dev' '  make dev        Build and install ctx-dev plus shell integration' '  make help       Show this help'

build:
	@mkdir -p "$(BUILD_DIR)"
	$(GO) build -o "$(BUILD_DIR)/ctx" ./cmd/ctx

build-dev:
	@mkdir -p "$(BUILD_DIR)"
	$(GO) build -o "$(BUILD_DIR)/ctx-dev" ./cmd/ctx

dev: build-dev
	@mkdir -p "$(DEV_INSTALL_DIR)"
	@mkdir -p "$(DEV_DATA_DIR)"
	install -m 755 "$(BUILD_DIR)/ctx-dev" "$(DEV_INSTALL_DIR)/ctx-dev"
	install -m 644 shell/ctx.sh "$(DEV_DATA_DIR)/ctx.sh"
	@printf 'Installed ctx-dev to %s/ctx-dev\n' "$(DEV_INSTALL_DIR)"
	@case ":$$PATH:" in *":$(DEV_INSTALL_DIR):"*) ;; *) printf 'Add this directory to PATH: %s\n' "$(DEV_INSTALL_DIR)" ;; esac
	@printf 'For current-shell use/clear, run:\n  source "%s/ctx.sh"\n' "$(DEV_DATA_DIR)"
