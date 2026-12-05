# One image that serves both the API and the built frontend.
#   docker build -t selfops .
#   docker run --env-file Backend/.env -e DATABASE_URL=... -p 8080:8080 selfops

FROM node:22-alpine AS web
WORKDIR /web
COPY Frontend/package.json Frontend/package-lock.json ./
RUN npm ci
COPY Frontend/ ./
RUN npm run build

FROM golang:1.25-alpine AS api
WORKDIR /src
COPY Backend/go.mod Backend/go.sum ./
RUN go mod download
COPY Backend/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/selfops ./cmd/api

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=api /out/selfops /selfops
COPY --from=web /web/dist /app/public
ENV BIND_ADDR=0.0.0.0 PORT=8080 STATIC_DIR=/app/public
EXPOSE 8080
USER nonroot
ENTRYPOINT ["/selfops"]
