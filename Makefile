# local development targets

.PHONY: test
test: mod-tidy generate
	CGO_ENABLED=1 go test -race -v ./...

.PHONY: mod-tidy
mod-tidy:
	go mod tidy

.PHONY: generate
generate: mod-tidy
	go generate ./...

.PHONY: build
build:
	goreleaser build --clean --single-target --snapshot

.PHONY: lint
lint:
	golangci-lint run

.PHONY: fuzz
fuzz: mod-tidy generate
	@pkgs=$$(go test -list='^Fuzz' ./... 2>/dev/null | awk '/^Fuzz/{f=1} /^ok/{if(f) print $$2; f=0}'); \
	for pkg in $$pkgs; do \
		go test -fuzz='^Fuzz' -fuzztime=10s -v "$$pkg" || exit 1; \
	done

.PHONY: cover
cover: mod-tidy generate
	go test -v -count=1 -covermode=atomic -coverprofile=cover.out -coverpkg=./... ./...
	go tool cover -html=cover.out

.PHONY: docs
docs:
	go run golang.org/x/pkgsite/cmd/pkgsite@latest -http=:8080
