FROM golang:1.26-alpine AS init

WORKDIR /build

COPY go.mod go.sum ./

RUN go mod download -x

COPY . .

WORKDIR /build

# delve for debug mode
FROM golang:1.26-alpine AS dlv
RUN CGO_ENABLED=0 go install github.com/go-delve/delve/cmd/dlv@v1.27.0

FROM init AS build
RUN CGO_ENABLED=0 go build -o /build/gotgbot ./main.go

FROM init AS build-debug
RUN CGO_ENABLED=0 go build -gcflags="all=-N -l" -o /build/gotgbot ./main.go



# light weight image for running
FROM alpine AS run
WORKDIR /app/gotgbot

COPY --from=build /build/monit-gotgbot .
ENTRYPOINT ["./gotgbot"]


FROM alpine AS run-debug
WORKDIR /app/gotgbot

COPY --from=build-debug /build/gotgbot .
COPY --from=dlv /go/bin/dlv .
ENTRYPOINT ["./dlv", "exec", "./gotgbot", "--headless", "--listen=:40011", "--api-version=2", "--accept-multiclient", "--continue"]
