FROM golang:1.22-alpine AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/server ./cmd/server \
    && CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/qualitycheck ./cmd/qualitycheck

FROM alpine:3.21

RUN apk add --no-cache ca-certificates wget \
    && addgroup -S app \
    && adduser -S -G app -u 10001 app
COPY --from=build /out/server /usr/local/bin/server
COPY --from=build /out/qualitycheck /usr/local/bin/qualitycheck

USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/server"]
