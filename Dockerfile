FROM golang:1.26.8-bookworm AS build

WORKDIR /src

COPY Chattie-Server/go.mod Chattie-Server/go.sum ./
RUN go mod download

COPY Chattie-Server/ ./
RUN mkdir -p /out \
    && CGO_ENABLED=0 GOOS=linux go build -tags netgo -ldflags="-s -w" -o /out/chattie-server .

FROM debian:bookworm-slim

ENV PORT=8080 \
    GEONAMES_CITIES_FILE=/app/data/geo/cities500.zip \
    GEONAMES_COUNTRIES_FILE=/app/data/geo/countryInfo.txt \
    PATH="/usr/lib/postgresql/18/bin:${PATH}"

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        ca-certificates \
        curl \
        gnupg \
    && install -d /usr/share/keyrings \
    && curl -fsSL https://www.postgresql.org/media/keys/ACCC4CF8.asc \
        | gpg --dearmor -o /usr/share/keyrings/postgresql.gpg \
    && echo "deb [signed-by=/usr/share/keyrings/postgresql.gpg] https://apt.postgresql.org/pub/repos/apt bookworm-pgdg main" \
        > /etc/apt/sources.list.d/pgdg.list \
    && apt-get update \
    && apt-get install -y --no-install-recommends postgresql-client-18 \
    && rm -rf /var/lib/apt/lists/* \
    && groupadd --system --gid 10001 chattie \
    && useradd --system --uid 10001 --gid chattie --home-dir /app --no-create-home chattie \
    && mkdir -p /app/uploads /app/exports \
    && chown -R chattie:chattie /app

WORKDIR /app

COPY --from=build --chown=chattie:chattie /out/chattie-server ./chattie-server
COPY --from=build --chown=chattie:chattie /src/locales ./locales
COPY --from=build --chown=chattie:chattie /src/templates ./templates
COPY --from=build --chown=chattie:chattie /src/data/geo ./data/geo

USER chattie

EXPOSE 8080

CMD ["./chattie-server"]
