FROM golang:alpine

RUN apk add --no-cache gcc musl-dev

WORKDIR /app

ENV GOTOOLCHAIN=auto

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN go build -o /usr/local/bin/stockflow-api ./cmd/api

EXPOSE 8080

CMD ["stockflow-api"]
