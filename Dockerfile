# syntax=docker/dockerfile:1

FROM golang:1.24-bookworm AS builder
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY *.go ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /gmail-mcp .

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /data
ENV GMAIL_MCP_DATA_DIR=/data
ENV GMAIL_MCP_OAUTH_REDIRECT=http://127.0.0.1:8099/oauth2/callback
ENV GMAIL_MCP_OAUTH_LISTEN=0.0.0.0:8099
EXPOSE 8099
COPY --from=builder /gmail-mcp /usr/local/bin/gmail-mcp
ENTRYPOINT ["/usr/local/bin/gmail-mcp"]
