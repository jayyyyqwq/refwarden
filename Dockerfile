# syntax=docker/dockerfile:1

# ---- build stage ----
FROM golang:1.24-alpine AS build
WORKDIR /src

# go.mod first so the module download layer is cached
COPY go.mod ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/refwarden ./cmd/refwarden

# ---- runtime stage ----
FROM alpine:3.25
RUN apk add --no-cache ca-certificates \
 && adduser -D -u 10001 app \
 && mkdir /data \
 && chown app /data

COPY --from=build /out/refwarden /usr/local/bin/refwarden

USER app
WORKDIR /data
ENTRYPOINT ["refwarden"]
CMD ["--help"]
