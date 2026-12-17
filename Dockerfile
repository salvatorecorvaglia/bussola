FROM node:24-alpine AS ui
WORKDIR /ui
RUN npm install -g pnpm@12.23.0
COPY frontend/ .
COPY backend/internal/api/openapi.json /backend/internal/api/openapi.json
RUN pnpm install --frozen-lockfile && pnpm check:api && pnpm build
FROM golang:1.26-alpine AS build
WORKDIR /go/src/bussola
COPY backend/ .
COPY --from=ui /ui/dist/ web/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /bussola .
FROM alpine:3.23
COPY --from=build /bussola /bussola
USER 65532:65532
EXPOSE 8080
HEALTHCHECK CMD wget -qO- http://127.0.0.1:8080/api/v1/health || exit 1
ENTRYPOINT ["/bussola"]
