FROM node:22-alpine AS build
WORKDIR /app
# Use the committed lockfile for a reproducible dependency graph.
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY . .
RUN npm run build

FROM nginx:1.27-alpine
COPY --from=build /app/dist /usr/share/nginx/html
# Carry a working config so the image is runnable without a bind mount; Compose
# mounts deploy/nginx.conf over this file for deployment.
COPY nginx.conf /etc/nginx/conf.d/default.conf
# Run the static server as the image's unprivileged nginx user on port 8080.
RUN sed -i 's|^pid .*;|pid /tmp/nginx.pid;|' /etc/nginx/nginx.conf \
 && chown -R nginx:nginx /usr/share/nginx/html /var/cache/nginx
USER nginx
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/ || exit 1
# Skip the root-oriented entrypoint scripts; Compose may override the config.
ENTRYPOINT ["nginx", "-g", "daemon off;"]
