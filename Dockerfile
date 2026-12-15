# syntax=docker/dockerfile:1

# Builder image. If go.mod asks for a newer Go, the toolchain is downloaded automatically.
ARG GO_VERSION=1.24

FROM golang:${GO_VERSION}-alpine AS build
WORKDIR /src

# Dependencies first: this layer is cached until go.mod / go.sum change.
COPY go.mod go.sum* ./
RUN go mod download

COPY . .

# Which binary to build: api (default) or worker (added in a later stage).
ARG SERVICE=api
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/app ./cmd/${SERVICE}

# Minimal runtime image without shell or package manager, runs as non-root.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/app /app
USER nonroot:nonroot
EXPOSE 8080
ENTRYPOINT ["/app"]
