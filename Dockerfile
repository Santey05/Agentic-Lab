FROM node:22-bookworm-slim AS frontend
WORKDIR /src/web
COPY web/package*.json ./
RUN npm ci --no-audit --no-fund
COPY web/ ./
RUN npm run build

FROM golang:1.27-bookworm AS backend
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY analytics.go categories.go main.go accounts.go query.go schema.sql ./
COPY internal/ internal/
RUN CGO_ENABLED=0 go build -trimpath -o /statement .

FROM debian:bookworm-slim
WORKDIR /app
RUN mkdir data && chown 10001:10001 data
COPY --from=backend /statement ./
COPY --from=frontend /src/web/dist ./web/dist
USER 10001:10001
ENV CONTAINER=1
EXPOSE 8080
ENTRYPOINT ["./statement"]

