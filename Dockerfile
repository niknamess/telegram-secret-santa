# Build stage
FROM golang:1.21-alpine AS builder

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG TARGETOS=linux
ARG TARGETARCH=amd64
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} \
    go build -trimpath -ldflags="-s -w" -o /out/secret-santa-bot .

# Runtime stage: CA certificates, timezone data and nonroot user are included.
FROM gcr.io/distroless/static-debian12:nonroot

WORKDIR /app
COPY --from=builder /out/secret-santa-bot /app/secret-santa-bot

USER nonroot:nonroot
ENTRYPOINT ["/app/secret-santa-bot"]
