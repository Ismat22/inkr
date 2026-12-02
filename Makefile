.PHONY: build install test demo clean

build:
	go build -o bin/inkr ./cmd/inkr

install:
	go install ./cmd/inkr

test:
	go vet ./...
	go test ./...

demo: build
	./bin/inkr testdata/sample.md

clean:
	rm -rf bin
