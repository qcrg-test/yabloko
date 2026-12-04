ARG NODE_IMAGE=node:24-alpine
ARG GO_IMAGE=golang:1.26-alpine
ARG RUNTIME_IMAGE=alpine:3.23

FROM ${NODE_IMAGE} AS frontend
WORKDIR /src/web
COPY web/package*.json ./
RUN --mount=type=cache,target=/root/.npm npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM ${GO_IMAGE} AS backend
WORKDIR /src
COPY go.mod go.sum ./
COPY cmd/ cmd/
COPY internal/ internal/
COPY web/assets.go web/
COPY --from=frontend /src/web/dist/ web/dist/
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build CGO_ENABLED=0 go build -trimpath -o / ./cmd/server ./cmd/demo-refresh

FROM ${RUNTIME_IMAGE}
RUN addgroup -S app && adduser -S -G app app && mkdir /data && chown app:app /data
USER app
COPY --from=backend /server /usr/local/bin/yabloko
COPY --from=backend /demo-refresh /usr/local/bin/demo-refresh
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/yabloko"]
