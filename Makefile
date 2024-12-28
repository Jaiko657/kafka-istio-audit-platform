.PHONY: fmt test build generate run-query run-ingestor run-producer

fmt:
	go fmt ./...

test:
	go test ./...

build:
	go build ./...

generate:
	buf generate

run-query:
	go run ./services/query-api/...

run-ingestor:
	go run ./services/ingestor/...

run-producer:
	go run ./services/producer/...

send-grpc:
	go run ./scripts/send_event_grpc.go
