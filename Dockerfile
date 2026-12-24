FROM node:26-alpine@sha256:5f34ae846dc28d3666d2929d94301a3cf79ca946c36f467525ee869dfb171e33 AS ui
WORKDIR /ui
RUN npm install -g pnpm@12.23.0
COPY frontend/package.json frontend/pnpm-lock.yaml frontend/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY frontend/ .
COPY resources/bussola.svg /resources/bussola.svg
COPY backend/internal/api/openapi.json /backend/internal/api/openapi.json
RUN pnpm check:api && pnpm build
FROM golang:1.27.5-alpine@sha256:8a75a689dd0c842764e6df05ff6d8a06fd2c2824f3668352f747bef28e6b39fa AS build
WORKDIR /go/src/bussola
COPY backend/ .
COPY --from=ui /ui/dist/ web/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /bussola .
FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /bussola /bussola
USER 65532:65532
EXPOSE 8080
HEALTHCHECK CMD ["/bussola", "healthcheck"]
ENTRYPOINT ["/bussola"]
