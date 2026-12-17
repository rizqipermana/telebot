FROM golang:1.22-alpine AS build
WORKDIR /app
COPY go.mod main.go ./
RUN go mod tidy && CGO_ENABLED=0 go build -o /bot .

FROM alpine:3.20
RUN apk add --no-cache tzdata ca-certificates
COPY --from=build /bot /bot
CMD ["/bot"]
