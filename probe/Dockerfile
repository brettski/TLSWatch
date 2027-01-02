FROM golang:1.27 AS build
WORKDIR /src
COPY . .
ARG VERSION=dev
RUN CGO_ENABLED=0 go build -trimpath -ldflags "-X main.version=$VERSION" -o /probe ./cmd/probe

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /probe /probe
ENTRYPOINT ["/probe"]
