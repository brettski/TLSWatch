FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod main.go ./
RUN CGO_ENABLED=0 go build -trimpath -o /ipv6test .

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /ipv6test /ipv6test
ENTRYPOINT ["/ipv6test"]
