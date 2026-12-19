# FinSight Agent · 财报核验与研究工作台

**一段年报解读有五个数字。哪两个错了？能指出原表在哪一页吗？**

从粘贴一段话开始。FinSight 标出金额、单位、期间与同比方向的差异。点数字可查计算过程和 PDF 原页。两份年报若对同一个历史年度采用不同口径，工作台并排列出原报数、比较列与同比差异。需要留档时，用户可以运行带证据的研究任务，复核报告副本，导出 Word、PDF 或 Markdown。

## 选择版本

| 版本 | 代码与启动说明 | 适用场景 |
| --- | --- | --- |
| **Go + TypeScript + React** | [go/](go/README.md) · [单机部署](go/docs/deploy.md) · [五轮实测与原始数据](go/docs/benchmark.md) | 新部署可单独上线 Go 和 MySQL，按需内嵌 React 或将静态站点分开托管 |
| **Java + Vue** | [backend/](backend) · [frontend/](frontend) · [启动步骤](#本机启动) | 原始实现，保留 Spring Boot、Flyway、分层模型及可选检索依赖 |

两版使用独立数据库和账号，不自动迁移历史数据。首次在新机器上运行 Go 后端与 MySQL，可执行下列命令。要同时看到工作台，在启动前把 `go/.env` 的 `FINSIGHT_TARGET` 改为 `site`。默认关闭公开注册，见[创建账号](go/README.md#三种运行方式)。

```sh
cd go
sh scripts/init-env.sh
docker compose up -d --build --wait
curl -fsS http://127.0.0.1:8080/readyz
```

## Java 与 Vue 版

以下截图、命令、配置和接口说明对应原 Java 与 Vue 版。Go 的启动、功能边界和验证命令单独维护在 [Go 版说明](go/README.md)。

![核验练习文本，给出两处差异、三项一致和利润拆解](docs/images/verification.png)

Java 17 · Spring Boot 3.4.3 · MyBatis · MySQL 8.4 · Vue 3 · PDFBox · 可选本地 Qwen3。当前研究内核是单个有预算和工具白名单的 Research Agent。仓库仍保留 A 股及 ETF 的研究、用户隔离知识库和后台管理能力。

> 仅作研究辅助，不构成投资建议。样例使用指定披露日的公开资料，不接收交易指令，不提供荐股、仓位建议、保证收益、自动交易或回测。

## 五分钟体验

1. **财报核验**　直接打开首页。贵州茅台 2025 年练习文本故意写错营业收入和归母净利润的同比方向。点击有差异的行，核对[年报第 6 页](https://static.cninfo.com.cn/finalpage/2026-04-17/1225114741.PDF#page=6)，试用定位、修正、撤销。把截止日从 2026-04-17 改到前一天，观察未披露状态。点击年度旁的链接图标可复制当前公司、年度和截止日，不包含原稿和问答。文本检查只覆盖已识别的数字，未核验的句子仍需人工阅读。
2. **问年报**　试问「每一百元营业收入能留下多少归母利润？」。本机模型只提议选哪项计算，Java 校验问题范围、确定数据列并用 `BigDecimal` 计算。所选年报之外的问题可能被拒绝。[路由方法、降级与 56 道回归题](docs/年报问答评测.md)。
3. **两期对照**　公开示例直接比较[海天味业 2024 年报第 7 页](https://static.cninfo.com.cn/finalpage/2025-04-03/1222994233.PDF#page=7)与[2025 年报第 8 页](https://static.cninfo.com.cn/finalpage/2026-03-27/1225038237.PDF#page=8)。仍是 2024 年的营业收入，两处基数相差 3,531,377.31 元。切换基数可见同比相差 0.0141 个百分点。系统不推断调整原因。
4. **上传年报**　登录后上传[青岛啤酒 2025 年报](https://static.cninfo.com.cn/finalpage/2026-03-27/1225036286.PDF#page=5)。录入「营业收入 324.73 亿元。归母净利润 1 亿元。第一季度营业收入 1 亿元。」三句分别得到一致、有差异、待核实。上传核验按次使用，文件不进入知识库。单份不超过 20 MB，要求可抽取的中文文本和明确的表头。只读前 24 页主要会计数据表的三行及比较列。[原件清单与不支持的样本](docs/年报原件验证.md)。
5. **研究工作台**　由首页「创建研究」进入，或在利润拆解处生成拆解报告。选择「启动研究」观察工具顺序，点击 `[E3]` 跳到证据，回放持久化事件。在「复核副本」交换两期数值、错配证据、按行修正，已归档报告保持不变。仅登录后可保存和查看个人报告。

![同一年度的两份披露、调整数与同比差异](docs/images/comparison.png)

## 本机启动

先准备 Java 17、Maven 3.9、Node 22.12+、npm 和一个空的 MySQL 数据库。前后端分两个终端运行。开发服务器将同源 `/api` 转发给本机 8000 端口。完整配置见下方可展开的「数据库、Windows 启动与可选模型配置」。

```sql
CREATE DATABASE IF NOT EXISTS finsight DEFAULT CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
```

建议把开发库地址、授权给该库的数据库账号及随机生成的 `finsight.auth.token-secret` 写在仓库外、仅自己可读的 `$HOME/.config/finsight/local.properties`，替换下列占位符。保留默认 Flyway 迁移，勿连接现有生产库。可选在线 API 密钥仅通过对应的环境变量提供。

```properties
server.address=127.0.0.1
spring.datasource.url=jdbc:mysql://127.0.0.1:3306/finsight?serverTimezone=Asia/Shanghai&allowPublicKeyRetrieval=true&useSSL=false
spring.datasource.username=<local-user>
spring.datasource.password=<local-password>
finsight.auth.token-secret=<random-development-secret>
```

```sh
# 终端一
cd backend
mvn spring-boot:run "-Dspring-boot.run.arguments=--spring.config.additional-location=file:$HOME/.config/finsight/local.properties"

# 终端二，从仓库根目录开始
cd frontend
npm ci
npm run dev -- --host 127.0.0.1
```

打开终端输出的前端地址。公开核验无需登录或外部 API Key。个人功能可在登录框内注册。Redis、ChromaDB、云模型、Tavily 和 TuShare 均可缺省。默认预置两家公司各两年摘录，原件下载仅用于额外验证。PDF 导出需要系统中的中文 TrueType 字体，也可以用 `finsight.export.font-path` 指定许可允许嵌入的 .ttf 文件。

**可选本地问答**　在仓库根目录执行下列命令，再给本地配置增加 `finsight.filing-router.enabled=true` 并重启后端。从 `backend` 以外启动时须把 `finsight.filing-router.directory` 设为 `local-model` 的绝对路径。模型仅供财报问答，未配置在线 LLM 时研究报告走可复核的规则规划和模板。界面分别标出两种路径。

```sh
npm ci --prefix local-model --ignore-scripts
node scripts/assets.mjs model
node scripts/assets.mjs model --verify
```

## 从原始数据到报告

```mermaid
flowchart LR
  A[公开摘录] --> T[证券和披露日检查]
  P[上传原件] --> X[PDFBox 识别表头和列]
  T --> V[金额与口径核对]
  X --> V
  X --> D[跨年比较]
  Q[问年报] --> M[本机意图候选]
  M --> V
  T --> R[研究任务]
  R --> E[证据账本]
  E --> C[指标或两种顺序的利润拆解]
  C --> G[引用与数字复核 · 合规 · 自动评测]
  G -->|通过| S[冻结快照与报告]
  S --> H[回放 · 复核副本 · 导出]
```

- `/api/filings` 提供公开摘录目录。`POST /api/filings/verify` 接收 `ticker`、`year`、`asOfDate`、`text`。`POST /api/filings/ask` 使用相同上下文和 `question`。若截止日早于披露日，核验不返回未披露的数字。
- `POST /api/filings/document/verify`、`/document/ask` 接收 multipart 的 `file` 和 `text` 或 `question`。`POST /api/filings/document/compare` 用两个同名 `files`，按证券和报告年度重新排序。示例为 `GET /api/filings/reconciliation/example`。上传路径需要登录，和会重建知识库的 `/api/upload` 分开。
- `POST /api/research-runs` 新增 `search_mode: "filing"` 与 `filing_year: 2025`。限定为公开目录的年度摘录，不强制调用外部数据源。`get_annual_filing` 绑定 12 条证据，常规年报对照产生 8 项指标。问题涉及拆解时改用 `decompose_profit_change`，共 13 项。仅对目录已有的财报生成这种报告。
- `POST /api/research-runs/{taskId}/check-draft` 接收 `{"markdown":"..."}`，按当前账号、已冻结快照及已通过且未删除的原报告重新核对。返回出错行、分类和建议值，不写回原件。严格核验仅适用于系统的年报模板，任意格式文章请使用首页的局部核验。

![已提交报告与执行轨迹](docs/images/research.png)

[查看复核副本](docs/images/draft.png) · [问答示例](docs/images/question.png) · [可复跑的后端与端到端验证](docs/年报原件验证.md#如何复跑)

### 留档后还能检查什么

在「任务记录」按问题或状态筛选，展开工具耗时与原始日志。打开对应报告，在预览里点击 E3，会切到独立页并聚焦这条证据的披露日和原件页码。选择同一会话的早期版本作为基线，左侧是旧版，右侧是当前版本。超过 500 行会提示截断。

![报告存档、原文与可跳转的证据](docs/images/archive.png)

### 如果研究到一半，服务重启了

[打开五组进程中断实录](docs/recovery/index.html) · [实验步骤与逐项断言](docs/进程中断恢复.md)。下载后直接用浏览器打开 `docs/recovery/index.html`，无须启动数据库。选择「写入报告时」，从序号 15 向后看。审核通过时数据库还没有正式报告。进程重启后，研究从最近完整轮次继续，重做综合和审核，最后只保存一份报告。

![两次执行的事件与中断位置](docs/images/recovery.png)

## 验证与局限

- [年报原件验证](docs/年报原件验证.md)中 16 份 PDF 有 15 份满足提取条件。扫描件、表格跨页、单位或表头无法确认的资料须人工处理。这些文件参与了适配，不能用它们估计任意年报的通过率。
- [报告审查回归](backend/src/test/java/com/zzy/finsight/component/review/AnnualReportGateTest.java)覆盖对调本期和上期、方向错误、引用错位等情况。副本复核只能核对指定结构，不能判断所有文字是否真实。
- [中断演练](scripts/check-restart.mjs)覆盖装有合成历史数据的 V1 库升级、两个真实写入点中断、工具额度用尽、三次中断和两个进程接管。外部系统可能已收到中断前的请求，恢复时仍可能再次访问。
- [完整集成检查](scripts/check-local.mjs)需要独立的开发库，会创建临时测试用户和研究任务。外部数据源及在线模型需单独验证。

<details>
<summary><strong>完整功能、Agent 循环与目录结构</strong></summary>

## 功能特性

- **受约束 Research Agent**：`POST /api/research-runs` 接收证券代码和自然语言研究问题，由 Planner 动态选择只读白名单工具，并通过 SSE 推送计划、工具调用、观察、重规划、综合、门禁和停止事件；`POST /api/stock-reports` 仅作为兼容入口转入同一 Runtime。
- **A股/ETF 解析**：普通 A 股支持 `6xxxxx -> .SH`、`0xxxxx / 2xxxxx / 3xxxxx -> .SZ`；常见 ETF 支持 `5xxxxx -> .SH`、`15xxxx / 16xxxx / 18xxxx -> .SZ`。
- **增量证据账本**：Planner 可按问题选择公司主档、TuShare 财务、公开行情、用户上传报告和问题导向的公开网页检索工具；每次工具观察增量合并、校验和去重证据，不再无条件执行全部 Provider。
- **ETF 深度快照**：ETF 聚合 TuShare `fund_daily`、`fund_basic`、`fund_nav`，保存 60 日 OHLC/成交量/成交额、基金资料、单位/累计净值、资产净值和同日折溢价；单接口失败按项降级。
- **确定性指标计算**：`FinancialMetricEngine` 使用 Java `BigDecimal` 计算关键财务指标；缺输入标记 `MISSING_INPUT`，外部数据源失败标记 `DATA_MISSING`。
- **公式审计与上下文隔离**：指标公式由 `MetricDefinitionCatalog` 版本化管理；报告复用摘要包含研究问题、截止日期、观察区间、研究深度、最终快照以及 Planner/toolset/policy 版本，历史 PASS 报告仍需重新通过当前门禁。
- **可恢复 Agent Runtime**：任务持久化请求、轮次、工具调用、预算消耗、停止原因、心跳、租约和 AgentState Checkpoint；SSE 客户端断开不影响后台执行，过期任务从最近完整轮次恢复，最多尝试 3 次。若崩溃前已打开但尚未提交下一轮，恢复会复用该 turn 的原始完整动作和 Planner 元数据，不重新生成可能改变工具参数的动作。
- **反馈感知 Replan 与模型分层**：重规划直接读取最近观察、门禁问题、补证据尝试和证据增量；普通动作优先 FAST，建计划、重规划和复杂恢复使用 SMART，结构失败自动升级并持久化模型、Token、耗时和合法率。
- **原子完成与可续传事件**：Planner 动作、工具结果、证据、turn、Checkpoint 和租约续期按轮次原子提交；PASS 报告、快照冻结、任务完成与版本化事件 outbox 在最终事务内一起提交。发布器通过数据库 claim、租约、退避和死信协调多实例，SSE 支持按 `Last-Event-ID` 回放缺口，实时流与历史 Trace 读取同一事件契约。
- **类型化只读工具**：Planner 参数先按工具 schema 解码为强类型命令，工具只读取不可变上下文并返回类型化 `ToolPayload`，状态变更统一由 Runtime reducer 串行应用。
- **可信度轨迹**：报告页展示 BM25/向量检索分数、证据有效率、阶段耗时、评审结果、快照哈希和缓存命中来源。
- **独立研究页**：`/reports/:reportId` 汇合报告版本、任务回放与证据账本，支持逐行版本对比、证据筛选、正文 `[E#]` 锚点和 ETF ECharts 行情图。
- **证据约束多空工具**：`BullBearCaseBuilder` 由 `build_bull_bear_cases` 工具调用，基于同一确定性指标/风险快照输出正反条件，每条事实论据绑定证据编号，并继续接受引用、合规和自动评测门控。
- **风险评分**：`FinancialRiskScorer` 按基本面、技术面、情绪面、消息面和市场环境输出五维风险评分、风险等级和缺失证据 warning。
- **引用与合规审查**：`CitationReviewer` 除检查证据数量、报告期和就近引用外，还会抽取正文中的百分比、倍数和金额并逐项对齐确定性指标/冻结证据；`FinancialComplianceReviewer` 检查免责声明、保证收益、内幕信息等风险表达。
- **分层评测门控**：所有股票和 ETF 都执行线上引用、数字、报告期和方向性观点硬门禁；离线 `dataset-v1` 另提供 20 个冻结报告样例、24 个检索标注、RAG 指标、历史基线和可选 LLM-as-Judge。
- **Bad Case 反馈与回放**：支持数字错、引用错、逻辑错、信息过期等反馈类型，并可回放 snapshot + evidence + metric。
- **报告库与导出**：支持报告列表、版本查看、Markdown/PDF/Word 导出、收藏、软删除和加入 RAG。
- **用户隔离知识库**：PDF 上传、报告加入 RAG、BM25/Chroma 检索和知识库清理均绑定当前登录用户，不跨用户共享文档。
- **本地可演示降级**：未配置 LLM、Tavily、TuShare、Redis 或 ChromaDB 时，仍可通过本地 fallback 跑通核心流程。

## 当前重构状态

- 固定的 `StockReportWorkflow`、`StockReportRunner`、旧恢复调度和阶段式检查点代码已经删除，`component.workflow` 包不再存在。
- 新执行内核位于 `agent/runtime`、`agent/planning`、`agent/tool`、`agent/memory` 和 `agent/event`；金融确定性计算、数据源和最终审查仍作为受控能力保留。
- 前端 Run 工作区已迁移到 `/api/research-runs`，支持研究问题、截止日期、观察区间和研究深度，并展示动态计划与工具轨迹。
- 旧 `/api/stock-reports` 请求会转换为默认研究问题后进入同一 Agent Runtime；反馈、回放和历史轨迹接口继续兼容。

## 技术栈

**Backend**

- Java 17
- Spring Boot 3.4.3
- Spring Web / Validation / MyBatis 3.0.4
- LangChain4j OpenAI-compatible ChatModel
- PDFBox
- MySQL
- Redis
- ChromaDB
- Tavily Search API
- SSE

**Frontend**

- Vue 3
- Vite
- Tailwind CSS
- markdown-it
- markdown-it-katex
- lucide-vue-next
- Vue Router
- ECharts

## Research Agent 运行循环

```text
ResearchQuestion -> Plan -> SelectTool -> Act -> Observe
                         ^                    |
                         |------ Replan ------|
                                              v
                                      Synthesize -> Guard -> Stop
```

Agent SSE 示例：

```text
data: {"step":"run_created","data":{...}}
data: {"step":"plan_created","data":{...}}
data: {"step":"tool_started","data":{...}}
data: {"step":"tool_completed","data":{...}}
data: {"step":"replanned","data":{...}}
data: {"step":"synthesis_completed","data":{...}}
data: {"step":"review_completed","data":{...}}
data: {"step":"run_completed","data":{...}}
data: [DONE]
```

## 目录结构

```text
FinSight-Agent/
├── backend/
│   ├── pom.xml
│   ├── src/main/
│       ├── java/com/zzy/finsight/
│       │   ├── auth/              # Bearer Token、密码和用户上下文支撑
│       │   ├── agent/             # Runtime、Planner、工具、状态、事件与恢复
│       │   ├── component/         # analysis/evaluation/marketdata/review 确定性组件
│       │   ├── config/            # CORS、LLM、异步执行器等配置
│       │   ├── controller/        # REST API 与 SSE 接口
│       │   ├── domain/stock/      # 股票领域模型、metric 指标定义和 reference 主档
│       │   ├── dto/               # API 请求响应、股票报告和导出 DTO
│       │   ├── infrastructure/    # Provider、MyBatis TypeHandler、序列化适配
│       │   ├── llm/               # OpenAI-compatible LLM 封装
│       │   ├── mapper/            # 纯 MyBatis Mapper 接口
│       │   ├── rag/               # PDF 解析、切片、embedding、ChromaDB 向量检索
│       │   ├── search/            # Tavily 搜索封装
│       │   └── service/           # Controller 面向的服务接口及 impl 实现
│       └── resources/
│           ├── application.yml
│           ├── financial-eval-set.json
│           ├── mapper/            # MyBatis XML SQL 与结果映射
│           └── db/                # Flyway 迁移、完整 schema 与手动升级脚本
│   └── src/test/resources/evaluation/ # 冻结评测集与版本化基线
├── frontend/                      # Vue 3 前端
├── docs/                          # 路线图、已实现能力、遗留问题、踩坑日志
└── README.md
```

</details>

<details>
<summary><strong>数据库、Windows 启动与可选模型配置</strong></summary>

## 快速启动

### 1. 准备 MySQL

先创建数据库：

```sql
CREATE DATABASE IF NOT EXISTS finsight
  DEFAULT CHARACTER SET utf8mb4
  DEFAULT COLLATE utf8mb4_unicode_ci;
```

本地连接配置直接维护在 `backend/src/main/resources/application.yml`：

```yaml
spring:
  datasource:
    url: jdbc:mysql://localhost:3306/finsight?useUnicode=true&characterEncoding=utf8&serverTimezone=Asia/Shanghai&useSSL=false&allowPublicKeyRetrieval=true
    username: root
    password: 123456

finsight:
  async:
    agent-threads: 8
    agent-queue-capacity: 32
    financial-provider-threads: 6
    financial-provider-queue-capacity: 24
    financial-provider-timeout: PT15S
  agent:
    max-turns: 8
    max-tool-calls: 12
    max-replans: 3
    max-evidence-recoveries: 2
    max-stagnant-turns: 3
    event-outbox-publish-interval-ms: 1000
    event-stream-poll-interval-ms: 1000
    event-outbox-claim-duration: PT30S
    event-outbox-immediate-grace: PT5S
    event-outbox-max-attempts: 8
    max-parallel-tools: 4
    timeout: PT180S
    tool-timeout: PT30S
```

Agent 和工具执行器都使用有界队列；队列满时拒绝新提交并记录 Micrometer 指标。单次工具和整体运行都有显式超时，不会无限占用线程。

数据库由 Flyway 自动管理：空库依次执行 V1～V7；V4 新增 Agent 轮次、工具调用和 AgentState Checkpoint，V5 增加单调 `lease_epoch` fencing，V6 增加 Planner 决策遥测、任务事件序号和事件 outbox，V7 增加 outbox claim/重试/死信状态以及 Planner 动作与 turn 的唯一关联。已有旧库通过 `baseline-version=1` 接管后执行增量迁移，`schema.sql` 保留为当前完整结构参考。

如需临时关闭自动迁移，需按顺序执行历史手动升级脚本；Research Agent 库至少依次执行 `upgrade-research-agent.sql`、`upgrade-durable-agent-turn-commit.sql`、`upgrade-agent-decision-outbox.sql` 和 `upgrade-agent-event-delivery.sql`，保证数据库结构与代码一致。

### 2. 启动后端

```powershell
cd backend
mvn.cmd spring-boot:run
```

默认服务地址：

```text
http://localhost:8000
```

健康检查：

```powershell
curl http://localhost:8000/
```

返回示例：

```json
{
  "status": "running",
  "backend": "java",
  "runtime": "bounded-research-agent"
}
```

### 3. 启动前端

```powershell
cd frontend
npm.cmd install
npm.cmd run dev
```

前端使用相对路径 `/api`，开发和预览环境默认代理到 `http://127.0.0.1:8000/api`。

## 环境变量

只有 API Key 使用环境变量，不读取全局 `OPENAI_API_KEY`，避免影响用户的全局 OpenAI / cc-switch 配置。模型、地址、超时、启用开关、MySQL、Redis、ChromaDB、认证和 RAG 阈值等其他配置直接维护在 `application.yml`。

API Key 配置：

```powershell
$env:API_KEY="your_llm_api_key"
$env:TAVILY_API_KEY="your_tavily_key"
$env:TUSHARE_API_KEY="your_tushare_token"
```

在同一个 PowerShell 窗口设置 Key 后再启动后端；如果通过 IntelliJ IDEA 启动，需要把 `API_KEY`、`TAVILY_API_KEY`、`TUSHARE_API_KEY` 加到对应 Spring Boot Run Configuration 的 Environment variables，然后重启后端。不要把真实 Key 写入 `application.yml`、README、Git 或前端代码。

`InvestmentReportWriter` 会使用 SMART 模型增强确定性报告草稿。LLM 只能改写叙述，引用、指标公式和风险明细由 Java 覆盖回确定性内容；未配置 Key、请求失败或输出缺少必要章节时自动回退模板。报告源码中的 `FinSight generation-mode: llm` / `template-fallback` 可用于确认实际生成方式。离线 Judge 使用 `finsight.llm.judge-model`，未单独配置时默认与 SMART 模型同名，并记录模型、Token、结束原因和耗时。

使用 TuShare 时，还需要在 `application.yml` 中把 `finsight.market.tushare.enabled` 改为 `true`。TuShare provider 只在 `hybrid` / `web` 股票报告模式下调用；`document` 模式不会访问外部行情接口。

</details>

<details>
<summary><strong>HTTP、流式事件与数据库参考</strong></summary>

## API 说明

### 健康检查

```http
GET /
```

### 上传 PDF 研究资料

```http
POST /api/upload
Content-Type: multipart/form-data
Field: files
```

限制：

- 最多 5 个文件
- 单文件最大 20 MB
- 总请求最大 50 MB
- 上传会重建当前登录用户的知识空间，不影响其他用户。

### 清空知识库

```http
POST /api/clear
```

该接口只清空当前登录用户的知识空间，不会删除其他用户的 PDF 或报告索引。

> 从旧版全局知识库升级时，原 `finsight_docs` 中未带 `knowledge_space` metadata 的记录不会自动归属任何用户；请重新上传 PDF，或在报告库重新执行“加入知识库”。

### 启动 Research Agent

```http
POST /api/research-runs
Content-Type: application/json
Accept: text/event-stream
```

请求示例：

```json
{
  "ticker": "600519",
  "research_question": "最近两个季度毛利率变化的主要原因是什么？",
  "thread_id": "optional",
  "as_of_date": "2026-08-12",
  "time_horizon": "2Y",
  "research_depth": "standard",
  "search_mode": "hybrid",
  "budget": {
    "max_turns": 8,
    "max_tool_calls": 12,
    "timeout_seconds": 180
  }
}
```

字段说明：

- `ticker`：普通 A 股或常见 ETF 的 6 位代码，也支持 `.SH` / `.SZ` 后缀。
- `research_question`：必填，决定计划、证据需求和工具选择。
- `as_of_date`、`time_horizon`：限定研究时点与观察区间。
- `research_depth`：支持 `quick`、`standard`、`deep`，映射到服务端预算上限。
- `search_mode`：支持 `document`、`hybrid`、`web` 和 `filing`（指定 `filing_year`）。
- `budget` 可选，只能收紧服务端预算。示例中的 `max_turns`、`max_tool_calls`、`timeout_seconds` 和历史驼峰字段均可用。进程失联前已登记的调用也占用工具额度。

Agent 重试与动态轨迹：

```http
POST /api/research-runs/{taskId}/retry
GET /api/research-runs/{taskId}/trace
GET /api/research-runs/{taskId}/events?afterSequence={sequence}
```

`events` 返回 `text/event-stream`，支持请求头 `Last-Event-ID: {sequence}`；服务端先回放该序号后的已提交事件，再接续实时流。前端主入口会在非终态连接意外中断时携带最后序号有限重连，重复事件仍由 `taskId + sequence` 幂等过滤。

旧 `POST /api/stock-reports` 继续接受原请求并转入同一 Runtime。历史报告的 Bad Case、回放和旧轨迹接口继续保留：

```http
POST /api/stock-reports/{taskId}/feedback
GET /api/stock-reports/{taskId}/replay
GET /api/stock-reports/{taskId}/trace
POST /api/stock-reports/{taskId}/retry
```

运行监控：

```http
GET /actuator/health
GET /actuator/prometheus
```

### 报告库

```http
GET /api/reports?keyword=agent&favoriteOnly=false
GET /api/threads/{threadId}/reports
GET /api/reports/{reportId}
GET /api/reports/{reportId}/export?format=pdf|docx|md
POST /api/reports/{reportId}/favorite?favorite=true
POST /api/reports/{reportId}/knowledge-base
DELETE /api/reports/{reportId}
```

登录后可从报告库点击“独立研究页”，或直接访问前端路由：

```text
/reports/{reportId}
```

该页面仍通过现有归属校验 API 读取报告、同会话版本、任务回放和步骤日志，不创建跨用户读取入口。

### 管理员后台

```http
GET /api/admin/users
PATCH /api/admin/users/{userId}/role
PATCH /api/admin/users/{userId}/status
GET /api/admin/tasks
GET /api/admin/tasks/{taskId}/logs
GET /api/admin/reports
DELETE /api/admin/reports/{reportId}
GET /api/admin/system/health
```

## 数据表

`backend/src/main/resources/db/schema.sql` 会创建核心表：

- `research_task`：任务主表。
- `agent_step_log`：Agent 阶段执行日志。
- `report`：报告内容和版本。
- `agent_turn`：Planner 每轮结构化动作、观察摘要、Token 和耗时。
- `agent_tool_call`：工具名称、参数摘要、结果、重试次数和稳定错误分类。
- `agent_planner_call`：Planner 决策类型、请求/实际模型、结构合法性、Token、耗时及动作对应的 turn。
- `agent_event_outbox`：带任务内单调序号的版本化 Agent 事件，以及 claim、重试、下次投递和死信状态。
- `checkpoint`：带状态版本、轮次和请求上下文指纹的 AgentState 快照。
- `stock_analysis_snapshot`：股票报告生成时的数据快照。
- `stock_evidence_item`：金融证据账本。
- `stock_metric_result`：Java 指标引擎计算结果。
- `stock_bad_case_feedback`：Bad Case 反馈和回放快照。
- `app_user`：用户账号与角色。
- `admin_audit_log`：管理员操作审计。

</details>

<details>
<summary><strong>构建、离线回归与在线评审</strong></summary>

## 测试与构建

后端测试：

```powershell
cd backend
mvn.cmd test
```

测试套件包含 `MySqlPersistenceIntegrationTest`：Docker 可用时会启动 MySQL 8.4，真实执行 Flyway V1→V7，并验证 Agent turn、tool call、Checkpoint、任务租约、Planner 遥测与 turn 关联、事件 outbox 和报告租户隔离；未启动 Docker 时可按[本机数据库验证](docs/年报原件验证.md#如何复跑)选择独立实例，均未配置则跳过。

确定性离线评测与显式基线更新：

```powershell
cd backend
mvn.cmd "-Dtest=FinancialEvaluationRegressionTest" test
mvn.cmd "-Dtest=FinancialEvaluationRegressionTest" "-Dfinsight.eval.update-baseline=true" test
```

评测产物写入 `backend/target/evaluation/<runId>/results.json` 和 `summary.md`。Judge 与真实数据冒烟默认关闭，缺少 Key 时状态为 `SKIPPED`：

```powershell
cd backend
mvn.cmd "-Dtest=LlmJudgeEvaluationTest" "-Dfinsight.eval.judge.enabled=true" test
mvn.cmd "-Dtest=LiveProviderEvaluationTest" "-Dfinsight.eval.live.enabled=true" test
```

后端打包：

```powershell
cd backend
mvn.cmd package -DskipTests
```

前端构建：

```powershell
cd frontend
npm.cmd run build
```

</details>

## 当前边界

- 当前仓库聚焦财报核验与研究报告，通用 `/api/chat` 入口已移除。
- 第一版是单体受约束 Agent，不引入 Supervisor、多 Agent、SQL/反射工具、交易执行、仓位建议或回测能力。
- 未配置真实 LLM 时 Planner 会明确标记 `DETERMINISTIC_FALLBACK`；该模式用于本地可运行和机制测试，不代表已经验证真实模型的规划质量。
- TuShare 真实 token、缓存、限速、接口权限错误提示仍需继续硬化；ETF `total_netasset` 展示单位也需真实数据复核。
- ETF 持仓、跟踪误差、申赎清单、普通股票行情图、高级技术指标、风险裁判、评测趋势管理页面、更多旧库变体升级和多实例并发容量验证属于后续增强。事件 outbox 死信当前只有数据库状态，仍需运维告警和管理入口；按任务轮询续传也需多实例压力测试后再决定是否引入通知通道。
