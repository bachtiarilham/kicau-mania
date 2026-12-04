FROM --platform=$BUILDPLATFORM golang:1.26-alpine AS build
ARG TARGETOS
ARG TARGETARCH
WORKDIR /src
COPY go.mod go.sum ./
COPY cmd/livestream ./cmd/livestream
COPY internal/livestream ./internal/livestream
COPY internal/media/model ./internal/media/model
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -trimpath -o /out/livestream ./cmd/livestream

FROM alpine:3.22
RUN apk add --no-cache ffmpeg && mkdir /snapshots && chown 10001:10001 /snapshots
COPY --from=build /out/livestream /usr/local/bin/livestream
USER 10001:10001
ENTRYPOINT ["/usr/local/bin/livestream"]
