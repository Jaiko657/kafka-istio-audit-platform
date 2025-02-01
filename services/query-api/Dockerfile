FROM golang:1.24-bookworm AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /query-api ./services/query-api/...

FROM gcr.io/distroless/static-debian12
COPY --from=builder /query-api /query-api
EXPOSE 8080
ENTRYPOINT ["/query-api"]
