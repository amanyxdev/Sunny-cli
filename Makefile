.PHONY: build

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "-X sunny/internal/update.Version=$$(git describe --tags --always --dirty)" -o sunny ./cmd/sunny
