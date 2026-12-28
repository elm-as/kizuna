# Se construit depuis la racine du dépôt : docker build -f backend/Dockerfile .
FROM golang:1.27-alpine AS build
WORKDIR /src
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /api ./cmd/api

# Image sans shell ni gestionnaire de paquets, utilisateur non privilégié.
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /api /api
COPY admin/ /admin/
ENV KIZUNA_ADMIN_DIR=/admin KIZUNA_ENV=production
EXPOSE 8080
ENTRYPOINT ["/api"]
CMD ["serve"]
