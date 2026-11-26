BIN := bluemang
PREFIX ?= $(HOME)/.local

.PHONY: build install uninstall test vet fmt clean release

build:
	go build -trimpath -o $(BIN) .

install: build
	install -d $(PREFIX)/bin
	install -m 0755 $(BIN) $(PREFIX)/bin/$(BIN)
	@echo "installed $(PREFIX)/bin/$(BIN)"

uninstall:
	rm -f $(PREFIX)/bin/$(BIN)

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

clean:
	rm -f $(BIN)
	rm -rf dist

release:
	@mkdir -p dist
	GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/$(BIN) .
	tar -czf dist/$(BIN)_linux_amd64.tar.gz -C dist $(BIN)
	@echo "built dist/$(BIN)_linux_amd64.tar.gz, attach it to a GitHub release"
