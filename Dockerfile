# syntax=docker/dockerfile:1

# ---------- 前端构建 ----------
FROM node:22-alpine AS webbuild
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

# ---------- 后端构建 ----------
FROM golang:1.26-alpine AS gobuild
WORKDIR /src
RUN apk add --no-cache ca-certificates
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=webbuild /web/dist ./internal/web/dist
ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_DATE=unknown
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath \
    -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT} -X main.buildDate=${BUILD_DATE}" \
    -o /out/upscout ./cmd/upscout

# ---------- 运行镜像 ----------
FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=gobuild /out/upscout /app/upscout
ENV PORT=8080 \
    DATA_DIR=/data \
    TZ=Asia/Shanghai
EXPOSE 8080
VOLUME ["/data"]
USER 65532:65532
ENTRYPOINT ["/app/upscout"]
