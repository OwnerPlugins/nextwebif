# NextWebif build
VERSION ?= 0.7.0
LDFLAGS  = -s -w -X github.com/denuemaster/nextwebif/server/internal/app.Version=$(VERSION)
DIST     = server/internal/app/dist
GOBUILD  = cd server && CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)"

.PHONY: all web server mock dev binaries ipk test clean

all: web server

# Build the SvelteKit UI and copy it into the Go binary's embed folder
web:
	cd web && npm ci --no-audit --no-fund && npm run build
	find $(DIST) -mindepth 1 ! -name .gitkeep -exec rm -rf {} + ; cp -r web/build/. $(DIST)/

# Binary for this machine
server:
	$(GOBUILD) -o ../bin/nextwebif .

# Demo mode with a simulated receiver on http://localhost:8090
mock: web server
	./bin/nextwebif -mock -config ./bin/config.json

# Frontend dev server with hot reload (run `make mock` or point it at a box first)
dev:
	cd web && npm run dev

# Receiver binaries: ARMv7 (Vu+ 4K, Zgemma, Octagon, GigaBlue 4K …), ARM64, MIPS (older boxes)
binaries:
	cd server && CGO_ENABLED=0 GOOS=linux GOARCH=arm GOARM=7 go build -trimpath -ldflags "$(LDFLAGS)" -o ../bin/nextwebif-linux-armv7 .
	cd server && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o ../bin/nextwebif-linux-arm64 .
	cd server && CGO_ENABLED=0 GOOS=linux GOARCH=mipsle GOMIPS=softfloat go build -trimpath -ldflags "$(LDFLAGS)" -o ../bin/nextwebif-linux-mipsel .
	cd server && CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags "$(LDFLAGS)" -o ../bin/nextwebif-darwin-arm64 .
	cd server && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "$(LDFLAGS)" -o ../bin/nextwebif-linux-amd64 .

i18n-update:
	python3 scripts/update_i18n.py

i18n-build: i18n-update
	cd web && npm run build
	go build -o nextwebif .

i18n-deploy: i18n-build
	scp nextwebif root@box:/usr/bin/nextwebif
	ssh root@box '/etc/init.d/nextwebif restart'

# opkg package for enigma2 boxes
ipk: web binaries
	VERSION=$(VERSION) ./packaging/build-ipk.sh

test:
	cd server && go test ./...
	python3 plugin/tests/test_bridge.py
	cd web && npm run check

clean:
	rm -rf bin web/build
	find $(DIST) -mindepth 1 ! -name .gitkeep -exec rm -rf {} +
