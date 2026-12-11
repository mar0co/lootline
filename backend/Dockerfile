# One image holds all three service binaries (api, content, deals);
# docker-compose.yml picks which one each container runs.

# --- build stage: full Go toolchain, thrown away afterwards ---
FROM golang:1-alpine AS build
WORKDIR /src
# Download dependencies first so Docker can cache this layer between builds.
COPY go.mod go.sum ./
RUN go mod download
COPY . .
# CGO off = fully static binaries that run on a minimal base image.
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./cmd/...

# --- runtime stage: no shell, no package manager, runs as a non-root user ---
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/ /usr/local/bin/
USER nonroot:nonroot
