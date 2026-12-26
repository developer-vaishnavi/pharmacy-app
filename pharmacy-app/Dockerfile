FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN go mod tidy && go test ./... && CGO_ENABLED=0 go build -o /server ./cmd/server

FROM alpine:3.22
USER nobody
COPY --from=build /server /server
ENTRYPOINT ["/server"]
