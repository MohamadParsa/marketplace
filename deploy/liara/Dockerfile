FROM node:22-alpine AS web
WORKDIR /repo
COPY apps/backoffice-web/package*.json apps/backoffice-web/
COPY apps/storefront-web/package*.json apps/storefront-web/
COPY apps/finance-web/package*.json apps/finance-web/
RUN npm --prefix apps/backoffice-web ci --no-audit --no-fund && npm --prefix apps/storefront-web ci --no-audit --no-fund
RUN npm --prefix apps/finance-web ci --no-audit --no-fund
COPY apps/backoffice-web/ apps/backoffice-web/
COPY apps/storefront-web/ apps/storefront-web/
COPY apps/finance-web/ apps/finance-web/
COPY packages/commerce-client/ packages/commerce-client/
COPY packages/date-controls/ packages/date-controls/
COPY packages/identity-client/ packages/identity-client/
COPY docs/user-guides/ docs/user-guides/
# مقدارهای انتشار صریح‌اند و هیچ .env محلی در context وارد نمی‌شود.
ARG VITE_MATOMO_SITE_ID
ARG VITE_MATOMO_MODE
RUN VITE_BACKOFFICE_REVIEW_LABELS=false npm --prefix apps/backoffice-web run build && \
    VITE_CATALOG_ONLY=false VITE_PDP_ADD_TO_CART=true VITE_MATOMO_SITE_ID="$VITE_MATOMO_SITE_ID" \
    VITE_MATOMO_MODE="$VITE_MATOMO_MODE" npm --prefix apps/storefront-web run build
RUN find apps/backoffice-web/build/assets apps/storefront-web/build/assets -type f \( -name '*.js' -o -name '*.css' \) -exec sh -c 'for f do gzip -9 -c "$f" > "$f.gz" || exit; done' sh {} +
RUN npm --prefix apps/finance-web run build

FROM golang:1.25-alpine AS api
WORKDIR /api
COPY apps/api/go.mod apps/api/go.sum ./
RUN go mod download
COPY apps/api/ ./
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /server ./cmd/api && CGO_ENABLED=0 go build -trimpath -o /migrate ./cmd/migrate && CGO_ENABLED=0 go build -trimpath -o /bootstrap-admin ./cmd/bootstrap-admin && CGO_ENABLED=0 go build -trimpath -o /catalog-import ./cmd/catalog-import && CGO_ENABLED=0 go build -trimpath -o /geography-import ./cmd/geography-import
RUN CGO_ENABLED=0 go build -trimpath -o /catalog-curate ./cmd/catalog-curate && CGO_ENABLED=0 go build -trimpath -o /home-sections-import ./cmd/home-sections-import
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /category-product-seo-import ./cmd/category-product-seo-import

FROM alpine:3.22 AS runtime-base
RUN apk add --no-cache ca-certificates tzdata su-exec && addgroup -S app && adduser -S -G app app \
    && mkdir -p /var/lib/cherriva/operation-logs && chown -R app:app /var/lib/cherriva

FROM runtime-base
ARG WEB_SURFACE=backoffice
ARG RELEASE_COMMIT=unknown
ARG RUNTIME_USER=app
RUN case "$WEB_SURFACE" in storefront|backoffice|finance) ;; *) exit 1 ;; esac
COPY --from=api /server /usr/local/bin/server
COPY --from=api /migrate /usr/local/bin/migrate
COPY --from=api /bootstrap-admin /usr/local/bin/bootstrap-admin
COPY --from=api /catalog-import /usr/local/bin/catalog-import
COPY --from=api /catalog-curate /usr/local/bin/catalog-curate
COPY --from=api /home-sections-import /usr/local/bin/home-sections-import
COPY --from=api /geography-import /usr/local/bin/geography-import
COPY --from=api /category-product-seo-import /usr/local/bin/category-product-seo-import
COPY --from=web /repo/apps/backoffice-web/build /app/backoffice
COPY --from=web /repo/apps/storefront-web/build /app/storefront
COPY --from=web /repo/apps/finance-web/build /app/finance
COPY db/migrations/ /app/migrations/
COPY data/iran-geography/iran-provinces-cities.json /app/data/iran-provinces-cities.json
COPY data/catalog-updates/category-product-seo-templates.json /app/data/category-product-seo-templates.json
# فقط شناسه عمومی نسخه؛ هیچ تنظیم یا secret در manifest قرار نمی‌گیرد.
RUN for surface in storefront backoffice finance; do \
      printf '{"commit":"%s","surface":"%s","mode":"full"}\n' "$RELEASE_COMMIT" "$surface" > "/app/$surface/release.json"; \
    done
COPY deploy/liara/start-server.sh /usr/local/bin/start-server.sh
USER ${RUNTIME_USER}
ENV PORT=8080 WEB_ROOT=/app/${WEB_SURFACE} WEB_SURFACE=${WEB_SURFACE} APP_ENV=production MIGRATIONS_DIRECTORY=/app/migrations OPERATION_LOG_DIR=/var/lib/cherriva/operation-logs
EXPOSE 8080
CMD ["/bin/sh", "/usr/local/bin/start-server.sh"]
