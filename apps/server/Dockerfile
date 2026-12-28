FROM golang:1.27.4-alpine AS build
RUN apk add --no-cache ca-certificates upx
WORKDIR /src
ENV GOCACHE=/go/build-cache
COPY go.mod go.sum ./
COPY internal/ebookmeta internal/ebookmeta
COPY internal/metasource internal/metasource
COPY internal/weread internal/weread
COPY internal/zlib internal/zlib
COPY plugins/noctua/schema plugins/noctua/schema
COPY core core
COPY apps/server apps/server
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/go/build-cache \
    CGO_ENABLED=0 go build -mod=readonly -trimpath -ldflags="-s -w" -o /noctua ./apps/server && \
    upx --best --lzma /noctua && mkdir -p /runtime/data/inbox /runtime/tmp

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build --chown=65532:65532 /runtime/data /data
COPY --from=build --chown=65532:65532 /runtime/tmp /tmp
COPY --from=build /noctua /noctua
USER 65532:65532
ENV NOCTUA_ADDR=:8787 NOCTUA_DATA_DIR=/data NOCTUA_IMPORT_DIR=/data/inbox
EXPOSE 8787
ENTRYPOINT ["/noctua"]
