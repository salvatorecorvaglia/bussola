FROM node:26-alpine@sha256:5f34ae846dc28d3666d2929d94301a3cf79ca946c36f467525ee869dfb171e33 AS ui
WORKDIR /ui
RUN npm install -g pnpm@12.23.0
COPY frontend/package.json frontend/pnpm-lock.yaml frontend/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY frontend/ .
COPY resources/bussola.svg /resources/bussola.svg
COPY backend/internal/api/openapi.json /backend/internal/api/openapi.json
RUN pnpm check:api && pnpm build
FROM golang:1.26.12-alpine@sha256:4d2cf55d41880773be5cf6ad35fbdd53d3555d44e476a7892594482eac973bbe AS build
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
