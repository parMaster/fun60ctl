BIN := fun60ctl

.PHONY: build test lint clean

# go-hid needs cgo. The version comes from the git commit via build info.
build:
	CGO_ENABLED=1 go build -o $(BIN) .

test:
	go test ./...

lint:
	golangci-lint run ./...

clean:
	rm -f $(BIN) $(BIN).exe
