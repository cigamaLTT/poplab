FROM golang:1.27-alpine AS build
WORKDIR /src
# Load tool: sends requests at a fixed rate and records each answer.
RUN CGO_ENABLED=0 go install github.com/tsenart/vegeta/v12@v12.12.0
COPY go.mod ./
COPY cmd/ cmd/
COPY ring/ ring/
COPY cache/ cache/
RUN CGO_ENABLED=0 go build -o /out/ ./cmd/...

FROM alpine:3.23
RUN apk add --no-cache iproute2-tc curl
COPY --from=build /out/ /usr/local/bin/
COPY --from=build /go/bin/vegeta /usr/local/bin/
COPY site/ /site/
COPY netem/ /netem/
