FROM node:24-alpine AS im
WORKDIR /opt/im
COPY im/package*.json ./
RUN npm ci --omit=dev --ignore-scripts
COPY im/bridge.mjs im/events.mjs ./
FROM node:24-alpine
COPY --from=im /opt/im /opt/im
ENV UNIWORKER_IM_BRIDGE=/opt/im/bridge.mjs
RUN apk add --no-cache ca-certificates tzdata curl && \
    cp /usr/share/zoneinfo/Asia/Shanghai /etc/localtime && \
    echo "Asia/Shanghai" > /etc/timezone
WORKDIR /app
COPY uniworker-linux-amd64 /app/uniworker
COPY dist /app/bin/dist
RUN addgroup -S -g 10001 uniworker && adduser -S -D -u 10001 -G uniworker -h /app uniworker && \
    chmod +x /app/uniworker /app/bin/dist/uniworker-agent-linux-amd64 && \
    mkdir -p /app/data && \
    chown -R uniworker:uniworker /app
USER uniworker
ENV UNIWORKER_ADDR=":8080" \
    UNIWORKER_DB_DRIVER="sqlite" \
    UNIWORKER_DB_DSN="/app/data/uniworker.db" \
    UNIWORKER_EMPLOYEES_DIR="/app/employees" \
    UNIWORKER_SKILLS_DIR="/app/skills" \
    UNIWORKER_AUTH_STRICT="true"
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD curl -fsS http://127.0.0.1:8080/healthz || exit 1
ENTRYPOINT ["/app/uniworker"]
