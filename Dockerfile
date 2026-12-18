FROM node:24-alpine@sha256:deb5d6677935319519001805859a80efb24b45a7e9e291f574809f3b938eba6f AS ui
WORKDIR /ui
RUN npm install -g pnpm@12.23.0
COPY frontend/package.json frontend/pnpm-lock.yaml frontend/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY frontend/ .
COPY resources/bussola.svg /resources/bussola.svg
COPY backend/internal/api/openapi.json /backend/internal/api/openapi.json
RUN pnpm check:api && pnpm build
FROM golang:1.26.12-alpine@sha256:d34389256c71ba781b9caf896befc399bc5327885fe91de8d3edf449a6c04b2c AS build
WORKDIR /go/src/bussola
COPY backend/ .
COPY --from=ui /ui/dist/ web/
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /bussola .
FROM alpine:3.23@sha256:469c9ea410b9215eaee7976ba6c0639039b444be8e5d638f7abbada189971eb2
COPY --from=build /bussola /bussola
USER 65532:65532
EXPOSE 8080
HEALTHCHECK CMD wget -qO- http://127.0.0.1:8080/api/v1/health || exit 1
ENTRYPOINT ["/bussola"]
