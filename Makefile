.PHONY: tui-dev solomon build install hot-install unsigned-hot-install install-prepare install-deploy install-announce test windows-smoke check-docs loc-chart server-stop desktop-dev desktop-build desktop-install gui-build gui-deps cursor-stop cursor-build cursor-bundle cursor-proxy-deps cursor-proxy-build cursor-proxy-test cursor-proxy-test-clean cloak-install clean-cursor-proxy clean-cursor-bundle clean-temp-exe

GOOS := $(shell go env GOOS)
ifeq ($(GOOS),windows)
SHELL := cmd.exe
.SHELLFLAGS := /c
OUT ?= solomon.exe
INSTALL_NAME := solomon.exe
else
OUT ?= solomon
INSTALL_NAME := solomon
endif

# Another account's checkout (e.g. a second Windows user building this tree)
# trips Git's "dubious ownership" check, which breaks the version stamp, VCS
# stamping in go build and the source snapshot. Running this Makefile already
# trusts the checkout, so let Git and every recipe started from here trust it.
ifndef GIT_CONFIG_COUNT
export GIT_CONFIG_COUNT := 1
export GIT_CONFIG_KEY_0 := safe.directory
export GIT_CONFIG_VALUE_0 := $(CURDIR)
endif

GO_BIN_DIR := $(strip $(shell go run ./scripts/install_path))
BIN_DIR ?= $(GO_BIN_DIR)
INSTALL_BIN := $(BIN_DIR)/$(INSTALL_NAME)
ifeq ($(GOOS),windows)
STANDALONE_NAME := solomon-standalone.exe
else
STANDALONE_NAME := solomon-standalone
endif
export CGO_ENABLED := 0
ifeq ($(GOOS),linux)
DESKTOP_TAGS := desktop,production,webkit2_41
else
DESKTOP_TAGS := desktop,production
endif
ifeq ($(GOOS),darwin)
STANDALONE_CGO := CGO_LDFLAGS="-framework UniformTypeIdentifiers"
endif
# $(dir) splits paths with spaces: hot_install passes STANDALONE_OUT explicitly.
STANDALONE_OUT ?= $(dir $(OUT))$(STANDALONE_NAME)
ifeq ($(GOOS),windows)
STANDALONE_BUILD = set CGO_ENABLED=1&& go build -tags $(DESKTOP_TAGS) $(LOCAL_BUILD_FLAGS) -o "$(STANDALONE_OUT)" ./cmd/solomon
else
STANDALONE_BUILD = CGO_ENABLED=1 $(STANDALONE_CGO) go build -tags $(DESKTOP_TAGS) $(LOCAL_BUILD_FLAGS) -o "$(STANDALONE_OUT)" ./cmd/solomon
endif

ifeq ($(GOOS),windows)
COMMIT ?= $(shell git rev-parse HEAD 2>NUL || echo unknown)
COMMIT_TIME ?= $(shell git show -s --format=%%cI HEAD 2>NUL || echo unknown)
else
COMMIT ?= $(shell git rev-parse HEAD 2>/dev/null || echo unknown)
COMMIT_TIME ?= $(shell git show -s --format=%cI HEAD 2>/dev/null || echo unknown)
endif
# Resolve once before recursive Make calls so CLI and desktop share a stamp.
# Every build checks origin's tags, falling back to local tags when unavailable.
# Ignore stale shell stamps, but preserve the stamp passed to recursive Make.
# Explicit overrides remain available as `make VERSION=... <target>`.
ifneq ($(SOLOMON_BUILD_VERSION_RESOLVED),1)
ifeq ($(origin VERSION),environment)
undefine VERSION
endif
endif
VERSION ?= $(shell go run ./scripts/build_version)
ifeq ($(origin VERSION),file)
VERSION := $(VERSION)
endif
export VERSION
export SOLOMON_BUILD_VERSION_RESOLVED := 1
# Compute source stamps on first use and retain them for subsequent recipes.
# Keep this lazy so targets that do not compile need no source snapshot.
SOURCE_TREE = $(eval SOURCE_TREE := $(strip $(shell go run ./scripts/source_identity)))$(SOURCE_TREE)
COMMIT_TREE = $(eval COMMIT_TREE := $(strip $(shell git rev-parse "HEAD^{tree}")))$(COMMIT_TREE)
LDFLAGS = -s -w -X github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands.version=$(VERSION) -X github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands.commit=$(COMMIT) -X github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands.commitTime=$(COMMIT_TIME) -X github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands.sourceTree=$(SOURCE_TREE) -X github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/agent/commands.commitTree=$(COMMIT_TREE)

# Locally installed binaries use caller paths to find the orchestrate sources.
LOCAL_BUILD_FLAGS = -ldflags="$(LDFLAGS)"
BUILD_FLAGS = -trimpath $(LOCAL_BUILD_FLAGS)

CURSOR_BUNDLER := go run scripts/cursor_bundler.go
CURSOR_PROXY_DIR := integrations/cursor

ifeq ($(GOOS),windows)
FIX_TTY =
PRINT_LINE = echo $(subst >,^>,$(1))
PRINT_BLANK = echo.
define INSTALL_STEP
	@echo.
	@echo -- $(1) --
	@$(2)
endef
define INSTALL_STEP_SKIPPED
	@echo.
	@echo -- $(1) --
	@echo     CloakBrowser already installed - skipped
endef
else
FIX_TTY = stty sane opost onlcr icanon echo 2>/dev/null || true;
PRINT_LINE = echo "$(1)"
PRINT_BLANK = echo ""
define INSTALL_STEP
	@$(FIX_TTY)
	@$(PRINT_BLANK)
	@echo "── $(1) ──"
	@echo "    $$ $(2)"
	@$(2)
	@$(FIX_TTY)
endef
define INSTALL_STEP_SKIPPED
	@$(FIX_TTY)
	@$(PRINT_BLANK)
	@echo "── $(1) ──"
	@echo "    → CloakBrowser already installed — skipped"
	@$(FIX_TTY)
endef
endif

tui-dev: export SOLOMON_TUI_WORKSPACE := $(CURDIR)
tui-dev:
	cd "tui prototipe" && go run ./cmd/tui-dev

cursor-stop:
	@$(FIX_TTY)
	$(QUIET)$(CURSOR_BUNDLER) stop $(QUIET_FLAG)
	@$(FIX_TTY)

server-stop:
	go run $(BUILD_FLAGS) ./cmd/solomon server stop

# Run Wails against the URL advertised by the running Solomon dev server.
desktop-dev:
	"$(MAKE)" gui-deps
	go run scripts/desktop_dev.go

# Build and register the native Windows application and its CLI launcher.
ifeq ($(GOOS),windows)
desktop-build: gui-deps
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts/build_desktop.ps1

endif

gui-deps:
	go run ./scripts/npm_deps gui

# Stage the production UI for both the local web server and Wails.
gui-build: gui-deps
	npm --prefix gui run build -- --logLevel warn
	go run scripts/gui_bundle.go
	@echo "GUI build complete."

# Native Linux builds require GTK 3 and WebKitGTK 4.1 development packages.
ifeq ($(GOOS),linux)
DESKTOP_DEVLIBS ?= $(if $(XDG_DATA_HOME),$(XDG_DATA_HOME),$(HOME)/.local/share)/solomon/desktop-devlibs
DESKTOP_PKGCONFIG := $(DESKTOP_DEVLIBS)/usr/lib/$(shell $(CC) -print-multiarch)/pkgconfig
ifneq ($(wildcard $(DESKTOP_PKGCONFIG)/webkit2gtk-4.1.pc),)
export PKG_CONFIG_PATH := $(DESKTOP_PKGCONFIG)$(if $(PKG_CONFIG_PATH),:$(PKG_CONFIG_PATH))
# Include the local root in CGO's cache key as well as pkg-config's search path.
export CGO_CPPFLAGS := $(CGO_CPPFLAGS) -I$(DESKTOP_DEVLIBS)/usr/include
endif
desktop-build: gui-build
	@bash -c 'source scripts/install.sh; ensure_linux_desktop_libraries build'
	mkdir -p gui/desktop/build/bin
	CGO_ENABLED=1 go build -tags production,webkit2_41 $(BUILD_FLAGS) -o gui/desktop/build/bin/solomon-desktop ./gui/desktop

endif

ifeq ($(GOOS),darwin)
desktop-build: gui-build
	cd gui/desktop && CGO_ENABLED=1 go run "github.com/wailsapp/wails/v2/cmd/wails@$$(go list -m -f '{{.Version}}' github.com/wailsapp/wails/v2)" build -skipbindings -nosyncgomod -m
endif

# Build the Cursor proxy sidecar (TypeScript -> dist/index.js).
cursor-proxy-deps: cursor-stop
	$(QUIET)go run ./scripts/npm_deps $(CURSOR_PROXY_DIR) $(QUIET_FLAG)

cursor-proxy-build: cursor-proxy-deps
	npm --prefix $(CURSOR_PROXY_DIR) run build

# Run the Cursor proxy TypeScript unit tests.
cursor-proxy-test: cursor-proxy-deps
	npm --prefix $(CURSOR_PROXY_DIR) test

# Run the Cursor proxy tests and clean up generated artifacts afterwards.
# Cleanup runs even if tests fail, while preserving the test exit code.
cursor-proxy-test-clean:
	@"$(MAKE)" cursor-proxy-test; status=$$?; "$(MAKE)" clean-cursor-proxy; exit $$status

# Remove generated Cursor proxy artifacts (test bundle dir + runtime guard dir).
clean-cursor-proxy:
ifeq ($(GOOS),windows)
	-cmd /C "if exist integrations\cursor\.test rmdir /S /Q integrations\cursor\.test"
	-cmd /C "if exist integrations\cursor\.solomon-cursor-guard rmdir /S /Q integrations\cursor\.solomon-cursor-guard"
else
	-rm -rf $(CURSOR_PROXY_DIR)/.test $(CURSOR_PROXY_DIR)/.solomon-cursor-guard
endif

cursor-build: cursor-stop
	$(QUIET)$(CURSOR_BUNDLER) build $(QUIET_FLAG)

cursor-bundle: cursor-build
	$(QUIET)$(CURSOR_BUNDLER) bundle $(QUIET_FLAG)

ifeq ($(GOOS),windows)
CLOAK_BROWSER_READY := 0
else
CLOAK_BROWSER_READY := $(shell bash -c 'source scripts/install.sh; cloakbrowser_ready' >/dev/null 2>&1 && echo 1)
endif

# Install the official CloakBrowser wrapper/browser and persist internal web
# runtime defaults. The standalone installers and the Makefile use the same
# implementation so hot-install cannot leave the native fallback missing.
ifeq ($(GOOS),windows)
cloak-install:
	powershell -NoProfile -ExecutionPolicy Bypass -File scripts/install.ps1 -CloakBrowserOnly
else
cloak-install:
	bash -c 'source scripts/install.sh; install_cloakbrowser; configure_runtime_defaults'
endif

solomon build: cursor-bundle gui-build
	go build $(BUILD_FLAGS) -o $(OUT) ./cmd/solomon

test: cursor-bundle
	go test ./... -count=1

# Ordinary developer commands (files, PowerShell modules, curl, Invoke-WebRequest,
# git, npm, pip) in the managed host shell and the AppContainer sandbox, with
# Windows PowerShell 5.1 and PowerShell 7. Needs an elevated terminal.
# SOLOMON_SMOKE_OFFLINE=1 skips the Internet checks; SOLOMON_SMOKE_STRICT=1 also
# runs the .NET HTTPS checks with a test proxy root in LocalMachine\Root.
windows-smoke:
	go test ./test/windows -run "^TestWindowsSmoke$$" -count=1 -v -timeout 20m

check-docs:
	go run scripts/check_doc_paths.go
	go run scripts/check_package_index.go

loc-chart:
	go run scripts/loc_chart.go scripts/loc_chart_render.go

ifneq (,$(wildcard ./.env))
include .env
export
endif

# The dotenv export must not evaluate build expressions for every child process.
# Recursive Make calls derive their own flags when they actually compile.
unexport SOURCE_TREE COMMIT_TREE LDFLAGS LOCAL_BUILD_FLAGS BUILD_FLAGS

# Prepare every artifact and dependency before interrupting the installed runtime.
install-prepare:
	@$(FIX_TTY)
	@$(PRINT_BLANK)
	@$(call PRINT_LINE,=== Prepare Solomon installation ($(VERSION)) ===)
	$(call INSTALL_STEP,Claude Sub dependencies,go run ./scripts/claude_deps)
	$(call INSTALL_STEP,Cursor proxy and bundle,$(CURSOR_BUNDLER) build --force)
	$(call INSTALL_STEP,Cursor proxy and bundle,$(CURSOR_BUNDLER) bundle)
	$(call INSTALL_STEP,GUI and desktop,"$(MAKE)" gui-build desktop-build)
	$(call INSTALL_STEP,CLI,go build $(LOCAL_BUILD_FLAGS) -o "$(OUT)" ./cmd/solomon)
	$(call INSTALL_STEP,Standalone,$(STANDALONE_BUILD))
ifneq ($(CLOAK_BROWSER_READY),1)
	$(call INSTALL_STEP,CloakBrowser,"$(MAKE)" cloak-install)
else
	$(call INSTALL_STEP_SKIPPED,CloakBrowser)
	@bash -c 'source scripts/install.sh; configure_runtime_defaults' >/dev/null
endif

# Called only by the coordinator, with both installed executables backed up.
install-deploy:
	$(call INSTALL_STEP,Prompt templates,"$(INSTALL_BIN)" templates install)
	$(CURSOR_BUNDLER) deploy-install "$(CURSOR_STAGE)" --progress
	@$(FIX_TTY)
	@$(PRINT_BLANK)
	@$(call PRINT_LINE,solomon -> $(INSTALL_BIN))

# All source installations use the same runtime handoff on every platform.
# The build runs here; the handoff runs detached and streams back, so this also
# works from a Solomon terminal. It waits for running chats unless NOW=1.
install hot-install desktop-install: QUIET := @
install hot-install desktop-install: QUIET_FLAG := --quiet
install hot-install desktop-install: install-announce cursor-bundle
	@$(FIX_TTY)
	@go run ./scripts/hot_install "$(INSTALL_BIN)" "$(MAKE)" "$(BIN_DIR)" $(if $(NOW),--now)
	@$(FIX_TTY)

install-announce:
	@$(call PRINT_LINE,Preparing the Solomon build...)

# hot-install with the Agent Permissions helper built from this checkout
# instead of the signed release helper, for working on cmd/solomonh.
# Works on every platform; asks for administrator authorization every time.
unsigned-hot-install: export SOLOMON_TEST_UNSIGNED_HELPER := 1
unsigned-hot-install: hot-install

clean-cursor-bundle:
ifeq ($(GOOS),windows)
	-cmd /C "if exist internal\integrations\cursor\bundle rmdir /S /Q internal\integrations\cursor\bundle"
else
	-rm -rf internal/integrations/cursor/bundle
endif

clean-temp-exe:
ifeq ($(GOOS),windows)
	-cmd /C "if exist solomon.exe~ del /F /Q solomon.exe~"
else
	-rm -f solomon.exe~
endif
