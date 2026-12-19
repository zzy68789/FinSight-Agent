# 在单台服务器运行 FinSight

命令从 `go/` 执行。最低依赖为 Docker Compose v2（启用 BuildKit）和 OpenSSL。服务器上只需要这一版的构建上下文，部署流水线把根目录设为 `go`，Dockerfile 设为 `Dockerfile`，后端目标设为 `api`。即使完整检出仓库，默认镜像也不包含 Java、Vue、JRE、Node、模型或测试年报。

## 新服务器

```sh
sh scripts/init-env.sh
docker compose config --quiet
docker compose up -d --build --wait
docker compose ps
curl -fsS http://127.0.0.1:8080/healthz
curl -fsS http://127.0.0.1:8080/readyz
curl -fsS http://127.0.0.1:8080/api/filings
```

| 路径 | 含义 |
| --- | --- |
| `/healthz` | 进程可以响应，数据库短暂故障不应导致无限重启 |
| `/readyz` | 检查 DB 连接，失败时先从入口摘除并检查数据库 |
| `/api/filings` | 公开样本，适合验证路由和响应体是否正确 |
| `/` | 后端镜像提供状态，`site` 镜像提供 React 页面 |

默认服务只映射宿主机 `127.0.0.1:8080`。MySQL 仅在 Compose 网络中可见，使用命名卷 `mysql-data`。首次创建会使用随机生成的两个不同密码，应用使用库内专用账号。不要把 `.env`、`docker inspect` 或完整 `docker compose config` 输出上传。已有数据卷时，修改 `.env` 不会修改数据库内的密码；先备份并协调轮换。日常停机用 `docker compose stop`，保留数据卷。

选择部署形态后将 `.env` 的 `FINSIGHT_TARGET` 固定为 `api` 或 `site`。重新执行 `docker compose up -d --build --wait` 即可切换。默认关闭注册。执行 [账号创建命令](../README.md#三种运行方式) 后通过私有窗口登录测试。上线前为管理员和日常研究分别建账号。

### 小内存单实例

```sh
docker compose -f compose.yaml -f compose.small.yaml up -d --build --wait
docker compose -f compose.yaml -f compose.small.yaml ps
```

覆盖文件把 MySQL buffer pool 从 128 MiB 调整到 64 MiB，日志缓冲区为 8 MiB，最大连接数 32，关闭 performance_schema。保留 InnoDB 和 binlog。Go 使用 2 个任务执行器、12 个数据库连接上限和 128 MiB 的 Go 堆运行时软目标。后者不限制独立 PDF 进程、应用的所有内存或 MySQL。不要把进程 RSS 的简单和当成服务器最低内存要求。[测量记录](benchmark.md)说明了额外开销和代价。

内存紧张时先在同架构构建机生成镜像，服务器只拉取或加载最终镜像。给操作系统、Docker、TLS 代理、备份、MySQL 临时表和流量留余量。检查实际并发、OOM 和数据库连接峰值后再定实例大小。在同一部署中持续使用相同的 Compose 文件组合。

## 已有 MySQL 只启动 Go

可单独部署到已有 **MySQL 8.4** 实例的全新库，无需启动 Compose 的 MySQL 服务。提前用数据库管理工具创建 `finsight_go`（`utf8mb4`）和仅限该库的账号，授予库内建表、修改结构、建索引及读写权限。数据表前缀为 `fs_`。不要把 Go 指向 Java 生产库。服务使用 MySQL 命名锁与迁移校验和，启动时自动应用 `internal/db/migrations`。如需先验收迁移可用同一镜像加参数 `migrate`。

```sh
docker build --target api -t finsight-local:api .
# 先在仓库外准备只读的数据库密码文件，确保容器内 UID 65532 可以读取。
# db.example.org 须替换为证书匹配、可从容器解析的数据库地址。
docker run -d --name finsight-api --restart unless-stopped \
  -p 127.0.0.1:8080:8080 --read-only --cap-drop ALL \
  --security-opt no-new-privileges --tmpfs /tmp:rw,noexec,nosuid,nodev,size=128m,mode=1777 \
  --mount type=bind,src=/etc/finsight/db-password,dst=/run/secrets/db,readonly \
  -e FINSIGHT_DB_ADDR=db.example.org:3306 -e FINSIGHT_DB_TLS=true \
  -e FINSIGHT_DB_NAME=finsight_go -e FINSIGHT_DB_USER=finsight_go \
  -e FINSIGHT_DB_PASSWORD_FILE=/run/secrets/db finsight-local:api
```

同机已有数据库容器可通过私有 Docker 网络和容器服务名互通。容器里的 `127.0.0.1` 指向容器自己。远端连接须启用 TLS 并让镜像信任签发证书的 CA。不要公开映射 3306。没有容器时可执行 `CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags="-s -w" -o finsight ./cmd/finsight`，运行前设置数据库变量。裸机可先用同版本、同架构的二进制执行 `./finsight prepare-pdf /path/to/private-cache`，再将 `FINSIGHT_CACHE` 指到该目录。仅使用自己构建的缓存，升级时重新生成。

### 配置项

| 进程变量 | 默认值与用途 |
| --- | --- |
| `FINSIGHT_ADDR` | 裸机 `127.0.0.1:8080`，镜像内 `:8080`，宿主端口由 Compose 的 `FINSIGHT_PORT` 选择 |
| `FINSIGHT_DB_ADDR` / `FINSIGHT_DB_NAME` / `FINSIGHT_DB_USER` | 裸机默认 `127.0.0.1:3306` / `finsight_go` / `finsight_go`。Compose 内由服务名访问 |
| `FINSIGHT_DB_PASSWORD` / `FINSIGHT_DB_PASSWORD_FILE` | 必选其一。服务拒绝 root 账号。Compose 初始化脚本使用前者 |
| `FINSIGHT_DB_TLS` | 独立进程可设 `true` 校验证书和主机名。默认 Compose 为同机私有桥接网络 |
| `FINSIGHT_WORKERS` | 1 至 8，默认 2。多个实例的连接池与队列吞吐须一起评估 |
| `FINSIGHT_REGISTRATION` | 默认 `false`，只允许从命令行创建用户。无公网滥用防护时保持关闭 |
| `FINSIGHT_MODEL_URL` / `FINSIGHT_MODEL_NAME` | 默认都为空。启用时同时指定完整的 Chat Completions 地址和模型 ID |
| `API_KEY` / `TUSHARE_API_KEY` / `TAVILY_API_KEY` | 独立进程可选。Compose 显式从 `FINSIGHT_MODEL_KEY` / `FINSIGHT_TUSHARE_KEY` / `FINSIGHT_TAVILY_KEY` 映射，不继承其他项目的通用模型密钥 |

## 入口、证书和长连接

推荐同域 HTTPS。反向代理部署在宿主机时使用以下 Nginx 片段。证书、域名、限速和日志保留由实际入口管理。`site` 直接代理全站。前端分离时保留 `/api/` 代理，将 `location /` 替换成静态文件配置。

```nginx
# 放在现有 HTTPS server 块内
location /api/ {
    proxy_pass http://127.0.0.1:8080;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header Connection "";
    proxy_buffering off;
    proxy_cache off;
    gzip off;
    proxy_read_timeout 300s;
    client_max_body_size 50m;
}
location / {
    proxy_pass http://127.0.0.1:8080;
    proxy_set_header Host $host;
}
# 静态分离时替换上面的 location /，不要同时配置两份
# root /srv/finsight/dist;
# location / { try_files $uri $uri/ /index.html; }
```

- 不缓存私有 API 和 SSE，不剥离 `Authorization`、`Idempotency-Key`、`Last-Event-ID`。检查外层 CDN 和负载均衡器也支持流式响应。允许 `/reports/{id}` 等深链接直接刷新。
- 对匿名核验、登录、注册、文件上传、模型和外部接口设置入口限流与日预算。进程按直接连接方地址对登录与注册合计限 40 次/分钟、启用模型的公开年报问答限 20 次/分钟，不信任客户端自报的转发头。代理后的用户会共享这两项限额。扩大用户量前，在可信入口区分真实访问者并评估该上限。不要记录请求正文、令牌、文档和模型输入。前端会话仅存当前标签的 `sessionStorage`，不要嵌入未经审核的脚本。
- 默认数据库没有公网端口，API 为非 root 只读容器。公网发布前仍需配置证书自动更新、监控、磁盘上限、备份留存和真实并发测试。留意 `/readyz`、5xx、429、任务排队时间、租约接管、数据库连接、容器峰值和磁盘利用率。

## 备份、恢复与回滚

在迁移或升级前，先等运行中的任务结束，暂停新写入。以下脚本导出一致性事务快照与迁移记录，`fs_sessions` 只导出表结构。备份中仍包含密码散列、私有资料和报告。写入仓库外新文件，另做加密和异机保存。

```bash
mkdir -p "$HOME/finsight-backups"
backup="$HOME/finsight-backups/$(date -u +%Y%m%dT%H%M%SZ).sql.gz"
bash scripts/backup.sh "$backup"
gzip -t "$backup"
```

在**同机独立的空卷**里演练恢复。每次都选新的项目名和空闲端口，保留原项目不动。恢复前不要启动应用，避免自动建表。以下步骤在同一个 Bash 会话中执行。

```bash
set -eo pipefail
trial="fs-restore-$(openssl rand -hex 5)"
export FINSIGHT_PORT=18080
docker compose -p "$trial" up -d --wait mysql
gzip -dc "$backup" | docker compose -p "$trial" exec -T mysql sh -ec \
  'MYSQL_PWD="$MYSQL_PASSWORD" mysql --user="$MYSQL_USER" --default-character-set=utf8mb4 "$MYSQL_DATABASE"'
docker compose -p "$trial" up -d --wait --no-build api
curl -fsS http://127.0.0.1:18080/readyz
unset FINSIGHT_PORT
```

核对报告数、重新登录后的报告摘要与证据，确认旧令牌无效。完成后用 `docker compose -p "$trial" stop` 停止演练实例并单独管理其卷。上线时把上个可用镜像按提交号保留，使用同一份变量配置与数据库快照。若表结构不向后兼容，将旧版连接到恢复出的独立库，验收后再切换代理。回滚时保留失败现场与新写入数据以便回查。

## 可选能力

**本机模型。** 在完整仓库内开发时，可复用仓库原有的 [Qwen3 本地模型](../../local-model) 与依赖。首次下载前核对来源和许可，预留约 1.1 GB 权重空间。该开发进程只绑定回环地址，不能对公网开放，也不包含在服务镜像或基准数据中。

```sh
# 终端一
npm ci --prefix ../local-model --ignore-scripts
node ../scripts/assets.mjs model
node ../scripts/assets.mjs model --verify
node scripts/local-router.mjs

# 终端二
FINSIGHT_TEST_QWEN=1 go test -p 1 -timeout=9m -count=1 -v -run '^TestLocal' ./internal/filing ./internal/agent
FINSIGHT_MODEL_NAME=Qwen3-1.7B-Q4_K_M \
FINSIGHT_MODEL_URL=http://127.0.0.1:8322/v1/chat/completions go run ./cmd/finsight
```

模型输出仅允许预定义目标，无法直接填数、决定 URL 或执行交易。未配置模型时使用规则。实测 56 道已有开发回归题，9 道在调用前被约束，47 道调用本机 Qwen3，其中原始选择 32 道命中、规则纠正 15 道，最终 56 道符合预期。规则单独运行在同一题集也能通过。这个结果只能用于回归，无法证明对新问题的准确率或模型带来的提升。

**外部服务。** 模型服务使用 HTTPS，明文只允许本机回环。设置第三方模型会让适用的提问发往该服务，接入前审查隐私与费用。TuShare 使用已授权接口获取[披露数据](https://tushare.pro/document/2?doc_id=33)及[基金行情](https://tushare.pro/document/2?doc_id=127)，基金净值与行情对齐日期后才计算折溢价。新闻线索来自 [Tavily Search](https://docs.tavily.com/documentation/api-reference/endpoint/search)。接口适配已使用本地响应样本测试，未用个人付费密钥验证线上权限、限频与所有证券覆盖率。私有资料检索不应依赖这些服务。

部署构建可参阅 [Docker 多阶段构建](https://docs.docker.com/build/building/multi-stage/)，PDF 实现依赖 [go-pdfium](https://github.com/klippa-app/go-pdfium) 的 WebAssembly 路径。发布二进制或镜像时需同时核对依赖的许可证与第三方声明。
