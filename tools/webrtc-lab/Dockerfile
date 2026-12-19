FROM node:22-alpine AS assets
WORKDIR /assets
RUN npm install --no-audit --no-fund --save-exact hls.js@1.6.13
FROM nginx:1.28-alpine
COPY --chmod=0644 nginx.conf /etc/nginx/conf.d/default.conf
COPY --chmod=0644 index.html player.js style.css /usr/share/nginx/html/
COPY --from=assets --chmod=0644 /assets/node_modules/hls.js/dist/hls.min.js /usr/share/nginx/html/hls.min.js
