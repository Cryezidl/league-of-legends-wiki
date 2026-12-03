FROM golang:1.26-alpine3.24 AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -o /out/wiki ./cmd/wiki

FROM alpine:3.24

RUN addgroup -S -g 10001 wiki \
    && adduser -S -D -H -u 10001 -G wiki wiki \
    && install -d -o wiki -g wiki -m 0700 /var/lib/wiki/media
COPY --from=build /out/wiki /usr/local/bin/wiki
COPY --chown=10001:10001 db/demo-media/ /var/lib/wiki/media/

USER wiki
ENV HTTP_ADDR=0.0.0.0:8080 MEDIA_DIR=/var/lib/wiki/media
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/wiki"]
