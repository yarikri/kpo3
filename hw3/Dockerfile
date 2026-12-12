FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY internal ./internal
COPY cmd ./cmd
ARG SERVICE
RUN CGO_ENABLED=0 go build -o /service ./cmd/${SERVICE}

FROM alpine:3.23
WORKDIR /app
COPY --from=build /service /app/service
ENTRYPOINT ["/app/service"]
