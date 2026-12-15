.PHONY: ui build test
ui:
	pnpm --dir web install --frozen-lockfile
	pnpm --dir web build

build: ui
	go build -o output/scrapio ./cmd

test:
	go test ./...
