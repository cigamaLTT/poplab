FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY cmd/ cmd/
RUN CGO_ENABLED=0 go build -o /out/ ./cmd/...

FROM alpine:3.23
RUN apk add --no-cache iproute2-tc curl
COPY --from=build /out/ /usr/local/bin/
COPY site/ /site/
ENTRYPOINT ["netem"]
