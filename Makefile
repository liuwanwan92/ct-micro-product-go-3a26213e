run:
	go run main.go

unit-tests:
	go test -count=1 -v ./...

functional-tests:
	go test -count=1 -tags integration -v ./functional_tests/

build:
	docker build . -t shadowshotx/product-go-micro
