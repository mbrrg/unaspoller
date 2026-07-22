# syntax=docker/dockerfile:1

# ---- Build stage -----------------------------------------------------------
# Pin to the Go 1.26 line to satisfy the `go 1.26.2` directive in go.mod.
FROM golang:1.26 AS build

WORKDIR /src

# Download modules first so this layer is cached unless go.mod/go.sum change.
COPY go.mod go.sum ./
RUN go mod download

# Build a fully static, stripped binary that can run in a scratch/distroless
# image (CGO disabled; this project is pure Go).
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build \
        -trimpath \
        -ldflags="-s -w" \
        -o /unaspoller .

# ---- Runtime stage ---------------------------------------------------------
# distroless/static provides CA certificates (for -verifyssl=true) and a
# non-root user, with no shell or package manager to minimise attack surface.
FROM gcr.io/distroless/static-debian12:nonroot

# The /metrics port (default -metricport). Informational; publish with -p.
EXPOSE 8090

# Copy in the binary. The :nonroot base already runs as uid 65532.
COPY --from=build /unaspoller /unaspoller

ENTRYPOINT ["/unaspoller"]
# Pass runtime flags via `docker run`, e.g. `-target=192.168.1.17 -verifyssl=false`.
# Provide the password via the UNAS_PW environment variable, never in the image.
