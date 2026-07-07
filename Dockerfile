FROM golang:1.22-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download && go mod tidy || true
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o encaixevaga-api ./cmd/api

FROM alpine:3.19
RUN apk --no-cache add \
    ca-certificates \
    tzdata \
    chromium \
    nss \
    freetype \
    harfbuzz \
    ttf-freefont \
    font-noto \
    poppler-utils

ENV TZ=America/Sao_Paulo
ENV CHROME_BIN=/usr/bin/chromium-browser
ENV ROD_BROWSER_BIN=/usr/bin/chromium-browser

WORKDIR /app
COPY --from=builder /app/encaixevaga-api .
COPY frontend ./frontend
EXPOSE 8080
CMD ["./encaixevaga-api"]
