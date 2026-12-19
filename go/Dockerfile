# 仅 Go 构建阶段会参与默认 api 目标，构建上下文始终为本目录。
FROM golang:1.26-alpine AS source
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download && go mod verify
COPY cmd ./cmd
COPY internal ./internal
ENV CGO_ENABLED=0

FROM source AS server
RUN --mount=type=cache,target=/root/.cache/go-build go build -trimpath -buildvcs=false -ldflags="-s -w" -o /finsight ./cmd/finsight

FROM node:24-alpine AS react
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-fund --no-audit --ignore-scripts
COPY web ./
RUN npm run build

FROM source AS bundle
COPY web/embed.go ./web/
COPY --from=react /web/dist ./web/dist
RUN --mount=type=cache,target=/root/.cache/go-build go build -tags ui -trimpath -buildvcs=false -ldflags="-s -w" -o /finsight ./cmd/finsight

# 预编译自身携带的 WASM。只复制构建生成的只读机器码，避免首个 PDF 请求支付编译成本。
FROM server AS parser
RUN GOMAXPROCS=2 GOMEMLIMIT=256MiB /finsight prepare-pdf /compiled && test -n "$(find /compiled -type f -size +1048576c -print -quit)" && chmod -R a=rX /compiled

FROM alpine:3.23 AS runtime
COPY --from=parser /compiled /opt/finsight-pdf
ENV FINSIGHT_CACHE=/opt/finsight-pdf
USER 65532:65532
ENV FINSIGHT_ADDR=:8080 FINSIGHT_REGISTRATION=false GOMAXPROCS=2 GOMEMLIMIT=160MiB
EXPOSE 8080
HEALTHCHECK --interval=20s --start-period=20s --timeout=4s --retries=3 CMD ["/finsight","healthcheck"]
ENTRYPOINT ["/finsight"]

FROM runtime AS site
COPY --from=bundle /finsight /finsight

FROM runtime AS api
COPY --from=server /finsight /finsight
