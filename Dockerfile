FROM golang:1.25.2 AS builder

WORKDIR /app

COPY go.mod ./
COPY . .

RUN go mod tidy
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /predictive-autoscaler ./cmd/autoscaler

FROM gcr.io/distroless/static-debian12

COPY --from=builder /predictive-autoscaler /predictive-autoscaler

ENTRYPOINT ["/predictive-autoscaler"]