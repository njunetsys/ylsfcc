FROM golang:1.21-alpine AS build
WORKDIR /src
COPY go.mod ./
RUN go mod download 2>/dev/null || true
COPY . .
ARG COMPONENT=gateway
RUN CGO_ENABLED=0 go build -o /out/app ./cmd/cloud-${COMPONENT}

FROM alpine:3.19
RUN apk add --no-cache ca-certificates
COPY --from=build /out/app /app
ENTRYPOINT ["/app"]
