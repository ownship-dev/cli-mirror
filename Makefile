# Releases are tags from v2.0.0, above every monorepo build (1.<commits>), so `ownship update` takes them.
VERSION ?= $(shell git describe --tags --exact-match --match 'v*' 2>/dev/null | sed 's/^v//' | grep . || echo dev)
# The hosted control plane, baked into official builds (mirrors the agent's
# CONTROL_PLANE_URL). Overridden only to point release builds at staging.
API_URL ?= https://api.ownship.dev
WEB_URL ?= https://ownship.dev
STATUS_URL ?= https://status.ownship.dev
LDFLAGS := -s -w \
	-X github.com/ownship/cli/internal/cli.Version=$(VERSION) \
	-X github.com/ownship/cli/internal/cli.DefaultAPIURL=$(API_URL) \
	-X github.com/ownship/cli/internal/cli.DefaultWebURL=$(WEB_URL) \
	-X github.com/ownship/cli/internal/statusurl.DefaultStatusURL=$(STATUS_URL)
BIN := ownship
# Release artifact basename, matching the bucket object <REL>-<os>-<arch> at
# assets.ownship.dev/cli/releases/<version>/.
REL := cli
DIST := dist

.PHONY: build install build-all installers installer-ui clean test

# Build for the host platform.
build:
	go build -ldflags "$(LDFLAGS)" -o $(BIN) .

# Build + install to /usr/local/bin.
install: build
	install -m 0755 $(BIN) /usr/local/bin/$(BIN)

# Cross-compile release binaries the install script downloads. Covers the
# platforms developers actually run: macOS, Linux and Windows on amd64 + arm64.
build-all:
	@mkdir -p $(DIST)
	GOOS=darwin  GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(DIST)/$(REL)-darwin-amd64 .
	GOOS=darwin  GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o $(DIST)/$(REL)-darwin-arm64 .
	GOOS=linux   GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(DIST)/$(REL)-linux-amd64 .
	GOOS=linux   GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o $(DIST)/$(REL)-linux-arm64 .
	GOOS=windows GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o $(DIST)/$(REL)-windows-amd64.exe .
	GOOS=windows GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o $(DIST)/$(REL)-windows-arm64.exe .
	@echo "$(VERSION)" > $(DIST)/version.txt
	@cd $(DIST) && shasum -a 256 $(REL)-* version.txt > checksums.txt
	@echo "Built $(VERSION) → $(DIST)/"

# MSI versions are major.minor.build with minor <= 255: a tag passes through, old 1.N builds were 1.0.N.
MSI_VERSION := $(shell echo "$(VERSION)" | awk -F. '/^[0-9]+\.[0-9]+\.[0-9]+$$/ { print; next } /^[0-9]+\.[0-9]+$$/ { print $$1 ".0." $$2; next } { print "0.0.0" }')

SETUP := install/windows/setup
SETUP_LDFLAGS := -s -w -H windowsgui -X main.version=$(VERSION)

# The window install-cli.sh and install-agent.sh show on a macOS or Linux desktop.
UI := install/ui
installer-ui:
	@mkdir -p $(DIST)
	cd $(UI) && CGO_ENABLED=0 GOOS=linux  GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o $(abspath $(DIST))/$(REL)-installer-ui-linux-amd64 .
	cd $(UI) && CGO_ENABLED=0 GOOS=linux  GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o $(abspath $(DIST))/$(REL)-installer-ui-linux-arm64 .
	cd $(UI) && CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o $(abspath $(DIST))/$(REL)-installer-ui-darwin-amd64 .
	cd $(UI) && CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o $(abspath $(DIST))/$(REL)-installer-ui-darwin-arm64 .

# The Windows installers (wixl and msibuild, or Docker): a one-window setup .exe for people,
# per-user, and an x64 .msi for managed machines; and the desktop window above. Re-lists the
# checksums to cover them.
installers: build-all installer-ui
	@mkdir -p $(SETUP)/payload
	gzip -9 -c $(DIST)/$(REL)-windows-amd64.exe > $(SETUP)/payload/ownship-amd64.exe.gz
	gzip -9 -c $(DIST)/$(REL)-windows-arm64.exe > $(SETUP)/payload/ownship-arm64.exe.gz
	cd $(SETUP) && GOOS=windows GOARCH=amd64 go build -trimpath -tags uninstaller -ldflags "$(SETUP_LDFLAGS)" -o payload/uninstall.exe .
	gzip -9 -f $(SETUP)/payload/uninstall.exe
	cd $(SETUP) && GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "$(SETUP_LDFLAGS)" \
		-o $(abspath $(DIST))/$(REL)-windows-installer.exe .
	install/windows/msi.sh $(MSI_VERSION) $(DIST)/$(REL)-windows-amd64.exe $(DIST)/$(REL)-windows-amd64.msi
	@cd $(DIST) && shasum -a 256 $(REL)-* version.txt > checksums.txt

test:
	go test ./...

clean:
	rm -rf $(BIN) $(DIST)
