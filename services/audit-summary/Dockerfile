FROM golang:1.24-bookworm AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /audit-summary ./services/audit-summary/...

FROM gcr.io/distroless/static-debian12
COPY --from=builder /audit-summary /audit-summary
EXPOSE 8082
ENTRYPOINT ["/audit-summary"]
