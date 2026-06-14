run:
	go run main.go

unit-tests:
	go test ./...

functional-tests:
	go test -tags integration ./functional_tests/...

build:
	docker build . -t shadowshotx/product-go-micro
