COMMIT  := $(shell git describe --always --dirty --exclude '*' 2>/dev/null || echo unknown)
LDFLAGS := -X main.commit=$(COMMIT)

export CGO_ENABLED = 0

.PHONY: run build web test e2e clean

run: build
	./bin/feedoptima

build: web
	go build -ldflags "$(LDFLAGS)" -o bin/feedoptima ./cmd/feedoptima

web: web/node_modules/.package-lock.json
	cd web && npm run --silent build

%/node_modules/.package-lock.json: %/package-lock.json
	cd $* && npm ci --no-audit --no-fund
	touch $@

test:
	go vet ./...
	go test ./...

e2e: build e2e/node_modules/.package-lock.json
	cd e2e && npx playwright install chromium && npx playwright test

clean:
	rm -rf bin web/dist/*.*
