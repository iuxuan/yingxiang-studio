# syntax=docker/dockerfile:1

# Stage 1: Build Vue 3 + Vite SPA bundle
FROM node:24-alpine AS frontend-builder
WORKDIR /src
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY index.html tsconfig.json vite.config.mjs ./
COPY docs/examples ./docs/examples
COPY public ./public
COPY src ./src
RUN npm run build

# Stage 2: Build Go API & standalone migration binary
FROM golang:1.27-alpine AS backend-builder
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api && \
    CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/migrate ./cmd/migrate

# Stage 3: Minimal production runtime tuned for 512MB / 0.1 CPU (Render Free Tier)
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata && \
    addgroup -S appgroup && adduser -S appuser -G appgroup

WORKDIR /app
COPY --from=backend-builder /out/api /app/api
COPY --from=backend-builder /out/migrate /app/migrate
COPY --from=frontend-builder /src/dist /app/dist

RUN mkdir -p /app/output && chown -R appuser:appgroup /app
USER appuser

ENV APP_ENV=production \
    AUTO_MIGRATE=true \
    STATIC_DIR=/app/dist \
    DATA_DIR=/app/output \
    GOMEMLIMIT=400MiB \
    PORT=10000

EXPOSE 10000
ENTRYPOINT ["/app/api"]
