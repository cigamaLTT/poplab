FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY ring/ ring/
COPY cache/ cache/
COPY world/ world/
RUN CGO_ENABLED=0 go build -o /out/ ./cmd/...

FROM alpine:3.23
RUN apk add --no-cache iproute2-tc curl
COPY --from=build /out/ /usr/local/bin/
# Load tool: sends requests at a fixed rate and records each answer.
COPY --from=grafana/k6:1.0.0 /usr/bin/k6 /usr/local/bin/
COPY k6/ /k6/
COPY site/ /site/
COPY netem/ /netem/
