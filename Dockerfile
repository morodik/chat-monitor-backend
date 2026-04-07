FROM golang:1.25-alpine AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o fullstack ./cmd/main.go



FROM python:3.10-slim

WORKDIR /app

RUN pip install --no-cache-dir torch --index-url https://download.pytorch.org/whl/cpu && \
    pip install --no-cache-dir transformers

COPY --from=builder /app/fullstack .

COPY predictor.py .


COPY stream_classifier_model ./stream_classifier_model

COPY .env* ./

EXPOSE 8080

CMD ["./fullstack"]