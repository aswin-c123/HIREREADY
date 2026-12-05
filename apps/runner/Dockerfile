# The runner starts sandbox containers through the host's Docker socket, so the
# image carries only the runner binary and the Docker CLI.
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/runner .

FROM docker:28-cli
COPY --from=build /out/runner /usr/local/bin/runner
EXPOSE 8090
ENTRYPOINT ["runner"]
