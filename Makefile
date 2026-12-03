BINARY := evyr
LDFLAGS := -s -w
PREFIX ?= /usr/local

.PHONY: build test vet fmt run install uninstall clean

build: vet
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) .

run: build
	./$(BINARY)

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

# Register evyr as a console command: after this, typing `evyr` anywhere
# launches the TUI. Override the location without root, e.g.:
#   make install PREFIX=~/.local
install: build
	install -d $(DESTDIR)$(PREFIX)/bin
	install -m 0755 $(BINARY) $(DESTDIR)$(PREFIX)/bin/$(BINARY)

uninstall:
	rm -f $(DESTDIR)$(PREFIX)/bin/$(BINARY)

clean:
	rm -f $(BINARY)
