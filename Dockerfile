FROM golang:1.26 AS build
WORKDIR /app
COPY go.mod ./
COPY go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN go build -o /out/api-server ./cmd/api-server

FROM debian:bookworm-slim
WORKDIR /app
COPY --from=build /out/api-server /usr/local/bin/api-server
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/api-server"]
