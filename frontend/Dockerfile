# --- build stage: compile the React app to static files ---
FROM node:24-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
RUN npm run build

# --- runtime stage: Caddy serves the files (Caddyfile is mounted by compose) ---
FROM caddy:2-alpine
COPY --from=build /app/dist /srv
