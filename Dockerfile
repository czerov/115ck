FROM golang:1.22-alpine AS builder

WORKDIR /src
COPY go.mod ./
COPY main.go ./
COPY internal ./internal
COPY web ./web
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/115ck .

FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=builder /out/115ck /115ck
ENV ADDR=:8080
EXPOSE 8080
ENTRYPOINT ["/115ck"]
