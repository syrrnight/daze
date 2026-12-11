FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod main.go libraries.go archive.go telegram.go ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/daze-addon .

FROM alpine:3.23
RUN apk add --no-cache ca-certificates && addgroup -S daze && adduser -S -G daze daze && mkdir -p /data && chown daze:daze /data
COPY --from=build /out/daze-addon /usr/local/bin/daze-addon
ENV ADDON_DATA_DIR=/data
EXPOSE 8788
USER daze
ENTRYPOINT ["/usr/local/bin/daze-addon"]
