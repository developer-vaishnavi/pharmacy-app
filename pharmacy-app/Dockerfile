FROM node:22-alpine AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web ./
RUN npm run build

FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY cmd ./cmd
COPY internal ./internal
RUN go mod tidy && go test ./... && CGO_ENABLED=0 go build -o /server ./cmd/server

FROM alpine:3.22
RUN mkdir -p /data/photos && chown nobody /data/photos
USER nobody
COPY --from=build /server /server
COPY --from=web /web/dist /web
ENTRYPOINT ["/server"]
