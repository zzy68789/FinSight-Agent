# FinSight Agent · Go 与 React 版

[返回双版本首页](../README.md) · [部署与恢复](docs/deploy.md) · [Java 和 Go 实测](docs/benchmark.md) · [版本差异](#版本差异)

把一段年报解读贴进工作台，逐项核对数字、期间、引用和同比方向。需要解释差异时，打开原页、切换比较基数，或从同一份披露生成带证据的研究报告。每次研究都可以查看工具选择、数据缺口和停止原因。

![财报核验工作台，练习稿有两处差异](docs/workbench.png)

**只需 Go 服务和 MySQL 8.4 即可运行。** 同仓的 Java、Vue、旧库和模型目录都不参与默认构建。可选 React 页面由同一进程提供。仅作研究辅助，不构成投资建议。

## 三种运行方式

在仓库根执行 `cd go`。下文命令均从本目录运行。首次部署使用带 BuildKit 的 Docker Compose v2 和 OpenSSL。

```sh
sh scripts/init-env.sh
docker compose up -d --build --wait
curl -fsS http://127.0.0.1:8080/readyz
curl -fsS http://127.0.0.1:8080/api/filings
```

| 要运行的内容 | 选择方式 | 运行时 |
| --- | --- | --- |
| 只要后端和新库 | 默认 `FINSIGHT_TARGET=api` | Go + MySQL，根路径返回服务状态 |
| 要完整工作台 | 把 `.env` 的 `FINSIGHT_TARGET` 改为 `site`，再执行 `docker compose up -d --build --wait` | Go 提供页面和 API，MySQL 存数据。Node 只在构建时运行 |
| 前端单独发布 | 选 `api`，另在 `web/` 执行 `npm ci --ignore-scripts && npm run build` | 把 `web/dist/` 放到静态服务，使用同域 `/api/` 反向代理和 SPA 回退 |

默认只绑定本机 [8080](http://127.0.0.1:8080/)，关闭公开注册。匿名可用内置样本。登录后可上传自己的年报、保存研究和反馈。在 Bash 中创建个人账号，密码从标准输入传入。管理员把 `create-user` 改为 `create-admin`，使用独立用户名。

```bash
read -rs -p '请输入新密码（至少 8 个字符，最多 72 字节）' account_password; echo
printf '%s\n' "$account_password" | docker compose exec -T api /finsight create-user analyst
unset account_password
```

首次启动使用独立的 `finsight_go` 数据库和 Compose 卷。没有默认口令，重复运行初始化脚本不会改写 `.env`。存量 Java 用户、会话和报告不会被迁入或覆盖。已有独立 MySQL 时，可以[只运行 API 镜像](docs/deploy.md#已有-mysql-只启动-go)。

## 验收一条完整链路

1. 进入「财报核验」，试用「修正 2 处并复核」和撤销。把贵州茅台 2025 年报截止日从 2026-04-17 调到前一天，检查未披露状态。系统只校验能识别且有依据的数字。
2. 在「问年报」输入「每一百元营业收入能留下多少归母利润？」。再试一个涉及其他公司的问题，检查范围限制。进入「两期对照」观察海天味业同一年度的原报数和比较列变化，核对[披露原件及页码](../docs/年报原件验证.md)。
3. 登录后「创建研究」，选择「正反条件」并开始研究。展开规划依据、观察和复核结果。打开已归档报告，点 `[E#]` 查原始证据。在「复核副本」调换两个引用，再检查错误定位。原归档内容保持不变。
4. 刷新运行页或断开再连接，核对事件序号和最终报告。继续同会话研究、对比版本，导出 Markdown、DOCX、PDF。把自己的报告加入资料库，再用「个人资料」提问。
5. 选择公开数据、ETF `510300` 和行情观察。未配置外部数据时应看到「证据不足」，不会生成虚构的行情、净值或通过报告。

## 代码导读

| 入口 | 关注点 |
| --- | --- |
| [cmd/finsight](cmd/finsight) | 服务、健康检查、创建账号、迁移和受限 PDF 子进程。编译标签 `ui` 决定是否内嵌页面 |
| [internal/filing](internal/filing) | 四份公开摘录、原件指纹、数字和单位核验、期间、利润拆解、比较列对照 |
| [internal/choice](internal/choice) 与 [internal/agent](internal/agent) | 有限目标选择、只读工具、按观察结果调整计划、预算、十进制计算、证据校验、归档和恢复 |
| [internal/db](internal/db) | MySQL 连接池、迁移锁、版本校验和与 `fs_` 表。已应用的 SQL 文件保持原样，新变更加后续迁移 |
| [internal/api](internal/api) | 登录、隔离、管理审计、SSE 续传、报告和反馈。路由总表在 [server.go](internal/api/server.go) |
| [internal/document](internal/document) 与 [internal/exporter](internal/exporter) | 有限页数的文本 PDF 解析、三种报告格式。扫描件需另做 OCR |
| [web/src](web/src) | React 19 + TypeScript 严格检查。按工作区加载，使用原生 fetch 读取带鉴权的事件流 |

### 从提问到归档

```mermaid
flowchart LR
  U[研究请求] --> Q[幂等入队]
  Q --> P[选定目标并检查预算]
  P --> T[只读工具]
  T --> O[观察与证据合并]
  O --> C[提交本轮与检查点]
  C -->|需要补证据| P
  C -->|证据就绪| R[复算与引用检查]
  R -->|通过| A[报告与完成事件同事务提交]
  R -->|未通过| S[停止并保留原因]
  P -->|超限或越界| S
```

- 默认规则路由，模型可选。模型只能从候选目标中选择，数值和引用由代码决定。`filing` 使用内置年报，`document` 检索个人资料，`web` 和 `hybrid` 可按需请求公开数据。新闻仅作线索。风险规则基于基本面，技术、情绪、消息和市场环境当前没有接入可验证信号，统一以占位分和警示列出。总分不能视为完整的风险评估。
- 注册和登录以外的私有请求带 `Authorization: Bearer <token>`。会话有效期 24 小时，退出或封禁可撤销。`POST /api/research-runs?async=true` 返回 `data.taskId`，去掉查询参数可直接读取 SSE。`Idempotency-Key` 在当前账号内重用相同请求，换内容需更换键。
- `GET /api/research-runs/{taskId}/events` 接收 `Last-Event-ID` 或 `afterSequence`，只传最后一个连续收到的序号。连接关闭不会取消任务。查看 `/trace`、`/replay`，或显式 `POST` 到 `/cancel`、`/retry`。兼容入口 `/api/stock-reports` 进入同一执行器。
- MySQL 负责队列和事件序号。实例用 `FOR UPDATE SKIP LOCKED` 领取任务，定期续租，提交时复查代次、租约和状态。进程退出后从持久化轮次恢复，未提交的读操作可能重做。第三方调用按实际重试计费，不保证只发生一次。
- 快速、标准、深入分别限制为 6/8/12 轮、6/12/16 次工具调用、60/180/240 秒。请求预算只能收紧上限。PDF 上传单个最多 20 MiB，每个请求最多 5 个、合计请求体 50 MiB。原件核验只检查前 24 页，资料库最多解析前 120 页。两种上传入口的数据保留范围不同。

示例请求体可以直接发到 `/api/research-runs`。

```json
{
  "ticker": "600519",
  "filing_year": 2025,
  "as_of_date": "2026-04-17",
  "search_mode": "filing",
  "research_depth": "standard",
  "research_question": "从同一份年报列出盈利和经营现金流的正反条件，分别给出证据。"
}
```

## 本机开发与测试

Go 1.26.7+，Node 22.12+（推荐 24），MySQL 8.4。开发服务只需先准备空库和该库专用账户，授予库内建表、索引及业务读写权限。Go 不自动读取 `.env`。用本地进程环境变量提供 `FINSIGHT_DB_ADDR`、`FINSIGHT_DB_NAME`、`FINSIGHT_DB_USER`、`FINSIGHT_DB_PASSWORD_FILE`，见[配置项](docs/deploy.md)。切勿把数据库口令交给前端。

```sh
# 终端一，使用独立开发库。需要自助注册时只在开发机临时开启。
FINSIGHT_REGISTRATION=true go run ./cmd/finsight
# 终端二，从 go 目录启动
cd web
npm ci --ignore-scripts
npm run dev
```

访问 [5174](http://127.0.0.1:5174/)，Vite 将 `/api` 转给本机 8080。可设置 `FINSIGHT_DEV_API` 覆盖代理目标。仅构建后端时无需安装 npm 依赖。

```sh
# 静态检查、竞态检测、单测和后端编译。竞态检测需要 C 工具链。
bash scripts/check.sh api
# 加入 React 的格式、单测、类型、产物与内嵌站点检查
bash scripts/check.sh all
# 使用 Docker 一次性创建与销毁专用 MySQL，包含真实数据库、进程恢复和 Chrome 端到端
bash scripts/test-stack.sh e2e
```

- 没安装 Chrome 可在 `web` 安装依赖并执行 `npx playwright install chromium`，随后从 `go` 目录执行 `PW_CHANNEL=chromium bash scripts/test-stack.sh e2e`。纯后端集成用 `bash scripts/test-stack.sh api`。
- `check.sh` 的默认测试跳过无配置的外部依赖。`test-stack.sh e2e` 使用临时账号，未提供年报样本时会明确跳过原件浏览器用例。原件扩展回归需要本地保存的[公开年报样本](../docs/年报原件验证.md)，通过 `FILINGS_DIR`、`FILINGS_EXTRA` 指定原件及扩展原件的绝对目录，文件名为 `六位代码-年份.pdf`。另有可选的 `FIN_TEST_PAGES`，读取已按页提取的 `*.pdf.json` 字符串数组缓存，不影响直接上传 PDF 的测试。测试库必须专用，名称以 `_test` 结尾。
- [可选本地 Qwen 回归与数据源配置](docs/deploy.md#可选能力)和[资源测量步骤](docs/benchmark.md)单独运行。未配置 Key 时不对第三方服务发起付费调用。

## 版本差异

| 能力 | Go + React | Java + Vue |
| --- | --- | --- |
| 部署 | `go/` 一套构建，默认后端和独立 MySQL | [backend](../backend) 与 [frontend](../frontend)，沿用原启动与 Flyway |
| 财报核验 | 十进制运算，WASM PDFium 提取，受限子进程 | BigDecimal、PDFBox |
| 研究规划 | 规则或受限模型选目标，由状态和观察选择工具，归档正文确定性生成 | 保留原分层模型规划、叙述增强及离线 Judge |
| 恢复和推送 | MySQL 租约、代次与事件日志，本机唤醒和跨实例轮询 | 保留原轮次、检查点和 outbox 投递 |
| 个人资料 | 按用户隔离、BM25 文本检索 | 保留原 BM25、可选向量检索和 Redis 能力 |
| 外部数据 | TuShare 与 Tavily 可选，股票、ETF 与新闻工具受披露范围约束 | 保留原数据源、评测和管理工具 |

两套工作台各自配套。Go 已验证核心用户流程及部分旧接口，未承诺完整替换 Java 的数据库、全部 JSON 字段、所有旧客户端或运维接口。现有数据不做自动迁移。模型和联网数据的边界、测试方法见部署文档。
