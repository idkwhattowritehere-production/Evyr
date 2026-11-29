BINARY := navidrome-tui
LDFLAGS := -s -w

.PHONY: build test vet fmt run clean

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

clean:
	rm -f $(BINARY)
