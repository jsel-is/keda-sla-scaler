FROM golang:1.23-bookworm AS build

WORKDIR /src
COPY go.mod ./
RUN go mod download

COPY . .
RUN go mod tidy
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /out/scaler ./cmd/scaler

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=build /out/scaler /scaler
USER nonroot:nonroot

EXPOSE 9090 8080
ENTRYPOINT ["/scaler"]
