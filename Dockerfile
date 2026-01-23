# Build stage
FROM golang:1.25-alpine AS builder

# Install git and ca-certificates (needed for fetching dependencies)
RUN apk add --no-cache git ca-certificates tzdata

# Set working directory
WORKDIR /app

# Copy .netrc for private repository access (if exists)
COPY .netrc* /root/.netrc
RUN if [ -f /root/.netrc ]; then chmod 600 /root/.netrc; fi

# Copy go mod files
COPY go.mod go.sum ./

# Download dependencies
RUN go mod download

# Copy source code
COPY . .

# Build the application
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o /app/bin/vihi-search-service ./cmd/server

# Final stage
FROM alpine:3.19

# Install ca-certificates for HTTPS requests
RUN apk --no-cache add ca-certificates tzdata wget

# Create non-root user
RUN addgroup -g 1001 -S vihi && \
    adduser -u 1001 -S vihi -G vihi

# Set working directory
WORKDIR /app

# Copy binary from builder
COPY --from=builder /app/bin/vihi-search-service .

# Change ownership to non-root user
RUN chown -R vihi:vihi /app

# Switch to non-root user
USER vihi

# Expose port
EXPOSE 8005

# Health check
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
    CMD wget --no-verbose --tries=1 --spider http://localhost:8005/health || exit 1

# Run the application
ENTRYPOINT ["./vihi-search-service"]
