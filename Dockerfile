FROM node:24-alpine AS frontend
WORKDIR /src/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run format:check && npm test && npm run build
FROM golang:1.25-alpine AS backend
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ cmd/
COPY internal/ internal/
RUN go vet ./... && go test ./... && CGO_ENABLED=0 go build -trimpath -o /kumo ./cmd/kumo
FROM alpine:3.22
RUN apk add --no-cache ca-certificates && addgroup -g 10001 kumo && adduser -D -H -u 10001 -G kumo kumo \
 && install -d -o kumo -g kumo -m 700 /backups
WORKDIR /app
COPY --from=backend /kumo /app/kumo
COPY --from=frontend /src/web/dist /app/web/dist
USER 10001:10001
EXPOSE 8080
ENTRYPOINT ["/app/kumo"]
