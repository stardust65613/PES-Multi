# Build Vue user site and Admin SPA
FROM node:22-alpine AS frontend-builder

WORKDIR /app

COPY frontend/package*.json ./
RUN npm ci

COPY frontend/ .

ARG VITE_API_BASE_URL=/api
ENV VITE_API_BASE_URL=${VITE_API_BASE_URL}

RUN npm run build

# Production web server
FROM caddy:2-alpine

COPY deploy/caddy/Caddyfile /etc/caddy/Caddyfile

COPY --from=frontend-builder /app/dist /srv
COPY --from=frontend-builder /app/dist-admin /srv-admin
