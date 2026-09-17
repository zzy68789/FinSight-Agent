# do not miss 问题日志

这份文档只记录明确指定要沉淀的问题。每条记录保持同一结构：发生了什么、原因、解决方式、结果。

## 优先级总览

| 优先级 | 编号 | 问题 | 状态 |
| --- | --- | --- | --- |
| P1 | 050 | 本机 Maven 实际使用 JDK 8，record 与模式匹配语法全部编译失败 | 已解决 |
| P1 | 051 | 报告文案中的全角引号被写成半角引号，Java 字符串字面量直接断裂 | 已解决 |
| P0 | 049 | 报告不安全渲染、知识库静默清理与任务失控会破坏用户信任 | 已完成首版修复，真实网络与下载验收待补 |
| P0 | 040 | outbox 有事件但实时 SSE 缺少可靠续传和多实例投递协调 | 已完成机制改造，运维与容量基线待补 |
| P0 | 039 | Replan 不消费反馈且 Planner 成本、补证据和停滞缺少独立控制 | 已完成机制改造，真实模型基线待补 |
| P0 | 036 | 新证据使派生结果失效但重复调用锁仍阻止重算 | 已完成 |
| P0 | 038 | Agent turn 分散写入导致状态不一致，工具和事件契约缺少统一恢复边界 | 已深化，MySQL 故障注入待补 |
| P0 | 035 | Reviewer 结果结构化但 Runtime 仍按自由文本路由 | 已完成 |
| P0 | 034 | 新增反思重写不等于去除固定工作流 | 已完成首版改造，真实模型验收待补 |
| P1 | 042 | 输入提示、Agent 权威身份和研究意图不能混用同一层契约 | 已完成首版，全市场主档待补 |
| P1 | 041 | 工作区拆分后状态保留与跨组件刷新链路容易丢失 | 已完成 |
| P1 | 043 | 研究表单不能确认名称候选且多处禁用规则容易漂移 | 已完成首版，浏览器组件回归待补 |
| P1 | 044 | 固定阶段流、质检和日志散落左栏导致运行状态重复解释 | 已完成首版，报告检查器待拆 |
| P1 | 046 | 创建任务与 SSE 绑定在同一请求，首次断线或刷新后难以恢复原任务 | 已完成机制改造，真实网络与 MySQL 故障验收待补 |
| P1 | 047 | 可比证券只有输入框会造成跨证券证据串用和不可审计比较 | 已完成首版，真实数据与浏览器联调待补 |
| P1 | 033 | 报告能力散落且 ETF 只有单点行情 | 已完成首版 |
| P1 | 032 | 有配置和组件不代表可靠性闭环 | 已完成首版，数据库容器实跑待补 |

## 001. 通用调研 Agent 不能直接输入 A 股股票代码生成投研报告

### 发生了什么

用户希望直接输入 A 股股票代码生成投研报告，但原有系统只有通用研究入口 `/api/chat`，无法按股票代码进入金融报告链路。

### 原因

原 `/api/chat` 面向通用研究问题，缺少股票代码解析、金融数据快照、财务指标和引用审查语义。即使通过 Prompt 拼接股票问题，也无法形成可复核的投研报告流程。

### 解决方式

新增独立股票报告链路 `/api/stock-reports`，并新增 `com.zzy.finsight.financial` 包。工作流拆为 `StockResolve -> DataSnapshot -> MetricEngine -> EvidenceCollect -> Writer -> Reviewer`，同时保留通用调研链路不变。

### 结果

A 股投研报告入口与通用调研入口解耦，后端 69 个测试通过。

## 002. 财务数字如果交给 LLM 计算，容易出现编造、口径不一致或无法复核

### 发生了什么

投研报告需要展示营收、利润率、ROE、资产负债率和现金流等关键指标，但如果直接让 LLM 推导数字，报告内容容易出现编造或口径不一致。

### 原因

LLM 对关键财务指标没有确定性约束，且原系统只把证据作为文本片段传入，没有结构化指标输入和固定公式。

### 解决方式

新增 `FinancialMetricEngine`，用 Java `BigDecimal` 计算营收同比、毛利率、净利率、ROE、资产负债率、经营现金流 / 净利润。缺少分子或分母时返回 `MISSING_INPUT`，不让模型补写关键数字。

### 结果

财务指标变成可复核的确定性计算结果，新增指标单元测试覆盖正常计算和缺失输入场景。

## 003. 公开行情、新闻或财报数据源不可用时，流程可能被外部依赖阻断

### 发生了什么

本地演示或开发环境中，金融 API、Tavily、ChromaDB 或已上传 PDF 可能缺失，股票报告流程容易被外部数据源失败中断。

### 原因

早期实现更偏向强依赖外部 API，没有把数据不可用视为可追踪的证据状态。

### 解决方式

`PublicMarketDataProvider` 捕获失败并写入 `DATA_MISSING` 证据。报告中明确显示缺失项，不输出荐股或估值判断。

### 结果

MVP 在外部数据失败时仍可跑通，缺失项可追踪，流程不会因为单个 provider 不可用直接中断。

## 004. Bad Case 缺少可回放的快照与证据绑定

### 发生了什么

计划要求后续能定位“数字错 / 引用错 / 逻辑错 / 信息过期”等 Bad Case，但原报告库只保存最终报告。

### 原因

缺少金融 snapshot、evidence、metric 与反馈之间的绑定关系，无法定位错误来自数据、指标、撰写还是引用审查。

### 解决方式

新增 `stock_bad_case_feedback`，反馈时绑定 `snapshot_json`；新增 `/api/stock-reports/{taskId}/replay`，用于查看 snapshot、evidence 和 metric。

### 结果

前端新增四类反馈按钮和回放入口，后续可以基于快照持续优化评测与报告质量。

## 005. PowerShell 执行多个 Maven 测试类时逗号会被解析成参数列表

### 发生了什么

在 PowerShell 中直接执行 `mvn.cmd -Dtest=A,B test` 会导致命令失败。

### 原因

PowerShell 对未加引号的逗号参数有特殊解析，会把它拆成参数列表，而不是按 Maven Surefire 期望的单个 `-Dtest` 字符串传入。

### 解决方式

给 `-Dtest` 参数加引号，例如 `mvn.cmd "-Dtest=StockCodeResolverTest,FinancialMetricEngineTest,CitationReviewerTest,StockReportControllerTest" test`。

### 结果

验证命令稳定执行，确认测试先因缺类失败，补实现后 10 个目标测试通过。

## 006. 外部参考项目更正后需要重新判断可迁移亮点

### 发生了什么

用户更正了两个外部参考项目，需要重新判断哪些能力适合借鉴到当前 A 股投研 Agent。

### 原因

之前参考项目不对应用户真正想看的项目，不能继续沿用旧结论。新项目分别偏 Python 金融团队工作流和 Java 多 Agent 财报报告。

### 解决方式

新增 `docs/外部金融项目借鉴执行计划.md`，只借鉴多角色、fan-out、风险评分、合规 issue、可视化呈现，不引入 Python/yfinance、SEC、美股自动交易或仓位建议。

### 结果

形成 P0/P1/P2 执行计划，并完成 P0/P1 核心实现，借鉴边界明确。

## 007. 股票数据源串行采集会拖慢 SSE 首屏反馈

### 发生了什么

股票数据源采集如果串行执行，后续接入更多 provider 后会拖慢 SSE 首屏反馈。

### 原因

原 `FinancialSnapshotBuilder` 按 provider 顺序采集，缺少每个数据源的阶段耗时和失败状态。

### 解决方式

`FinancialSnapshotBuilder` 改为 provider fan-out 并行，`FinancialSnapshot` 增加 `stageResults`，前端展示每个数据源状态、耗时和证据数。

### 结果

新增并行测试证明两个慢 provider 总耗时低于串行，数据源失败也能保留降级证据。

## 008. 报告缺少金融合规约束

### 发生了什么

报告只有引用审查，缺少“不能保证收益、必须提示风险”的金融合规约束。

### 原因

`CitationReviewer` 关注证据和数字口径，不负责判断保证收益、内幕信息、免责声明等合规文本。

### 解决方式

新增 `FinancialComplianceReviewer` 和 `FinancialComplianceReviewResult`。Reviewer payload 返回 `compliance`，最终通过条件改成引用审查和合规审查都 PASS。

### 结果

前端新增合规状态和 issue 列表，后端新增 4 个合规测试，报告边界更清晰。

## 009. 风险评分把“未见重大利空”误判为负面风险

### 发生了什么

风险评分中“未见重大利空”被错误识别成负面风险。

### 原因

简单关键词命中先匹配了“利空”，没有处理中文否定和中性语义。

### 解决方式

`FinancialRiskScoringService` 调整为优先匹配“平稳、中性、未见重大利空”等中性或正向语义，再识别负面词。缺失证据仍按中性偏谨慎给分。

### 结果

风险评分测试通过，报告能输出五维风险评分和原因，避免该类假阳性风险。

## 010. `financial-eval-set.json` 只有样例定义，不能真正约束报告质量

### 发生了什么

项目已有 `financial-eval-set.json`，但它只是样例定义，不能自动评价生成报告。

### 原因

缺少加载评测集、计算指标、接入股票报告收尾阶段的评测 Module。

### 解决方式

新增 `FinancialEvaluationService`、评测结果模型和 `evaluation` SSE 事件。命中默认样例时，把评测结果纳入最终状态。

### 结果

评测指标可在前端和日志中展示，报告质量具备可回归基础。

## 011. 股票代码能解析交易所，但公司名称和行业仍显示“待识别”

### 发生了什么

股票代码能解析到交易所，但公司名称和行业仍显示“待识别”。

### 原因

没有稳定本地主档，公开搜索失败时公司主体信息也会缺失。

### 解决方式

新增 `AShareCompanyDirectory` 和 `AShareMasterDataProvider`，为 10 个评测样例股票输出公司名称、行业和 `LOCAL_CONTEXT` 证据。只补公司主档，不冒充实时行情或估值数据。

### 结果

评测样例具备稳定主体识别，股票解析和 provider 单测通过。

## 012. 长流程任务和 provider 并发使用无界线程池或默认公共线程池

### 发生了什么

长流程任务和 provider 并发使用无界线程池或默认公共线程池，后续并发任务增加时资源不可控。

### 原因

`ResearchTaskService`、`StockReportService` 内部使用 `newCachedThreadPool()`，`CompletableFuture.supplyAsync()` 未指定执行器。

### 解决方式

新增 `AsyncExecutionConfig`，注入 `workflowExecutor` 和 `financialProviderExecutor`，并用环境变量控制线程数。

### 结果

通用研究、股票报告和金融 provider fan-out 改为 Spring 管理的有界执行器，快照并行测试和相关目标测试通过。

## 013. TuShare API 已获取，但项目缺少授权行情 provider

### 发生了什么

用户已经获取 TuShare API，但项目没有单独证券行情 API Key 配置和授权行情 provider。

### 原因

原金融公开数据只通过 `PublicMarketDataProvider` 复用 Tavily 搜索摘要，无法把 TuShare 财务和行情字段转成可复核证据。

### 解决方式

新增 `TushareMarketDataProvider` 和 `finsight.market.tushare.*` 配置，token 使用 `TUSHARE_API_KEY`，其余参数直接维护在 `application.yml`，并把 `income`、`balancesheet`、`cashflow`、`daily_basic` 转成金融证据。

### 结果

目标测试 4 个通过，真实 token 由用户本地配置后联调，API Key 不进入前端或仓库。

## 014. 输入 `588200` 分析股票时前端只显示“网络异常”

### 发生了什么

点击“分析股票”输入 `588200` 后，前端只显示“网络异常”，浏览器 Network 中 `/api/stock-reports` 返回 500。

### 原因

`588200` 属于 5 开头的沪市基金 / ETF 类代码，当前 `StockCodeResolver` 只支持普通沪深 A 股股票。工作流快速抛出业务异常后，`SseService.completeWithError` 会让 SSE 首包变成 HTTP 500。

### 解决方式

保持 MVP 边界不扩展 ETF / 基金报告，改为发送 `error` SSE 事件并在前端读取后端 message，同时把解析器错误文案改为“当前仅支持沪深 A 股普通股票代码”。

### 结果

`StockReportControllerTest,StockCodeResolverTest` 8 个目标测试通过，前端构建通过。用户会看到明确的不支持原因，不再被误导为网络问题。

## 015. 支持 ETF 时不能复用普通股票财务指标口径

### 发生了什么

用户同意将 `588200` 这类 ETF 代码纳入分析入口，但如果只放行 5 开头代码，系统会继续按普通上市公司股票生成 A 股投研报告。

### 原因

原 `StockSubject` 没有资产类型，`StockCodeResolver` 只能区分交易所，`FinancialMetricEngine`、`TushareMarketDataProvider` 和 `InvestmentReportWriter` 都默认使用普通股票财务报表口径。ETF 没有上市公司营业收入、毛利率、ROE 等指标，直接复用会造成报告口径错误。

### 解决方式

新增 `StockAssetType.ETF` 并贯穿 `StockSubject`；解析器支持沪市 `5xxxxx`、深市 `15xxxx/16xxxx/18xxxx` ETF；TuShare ETF 分支优先调用 `fund_daily`，指标引擎只输出 ETF 收盘价、涨跌幅和成交额；报告模板改为 ETF 研究报告，不再展示 ROE、毛利率等公司财务章节。

### 结果

`588200` 可进入 ETF 报告链路，前端入口统一为“证券代码分析”，解析日志显示“ETF解析”。`StockCodeResolverTest,FinancialMetricEngineTest,InvestmentReportWriterTest,TushareMarketDataProviderTest` 目标测试通过，ETF 基础支持已落地；基金净值、持仓、规模和跟踪误差仍作为后续增强。

## 016. 项目读取全局 OPENAI_API_KEY 会影响 cc-switch 配置

### 发生了什么

用户删除了项目中的 `OPENAI_API_KEY`，因为这个全局变量会影响本机 `cc-switch` 相关配置，希望 FinSight 改用自己的环境变量名。

### 原因

`application.yml` 直接通过 `${OPENAI_API_KEY}` 读取 LLM Key，项目配置和本机全局 OpenAI-compatible 工具共享同一个变量名。只要 `cc-switch` 切换或清理该变量，FinSight 的 LLM 配置也会被连带影响。

### 解决方式

将后端 LLM API Key 改为用户指定的环境变量 `API_KEY`，其余 LLM 参数直接维护在 `application.yml`；README 和本地降级提示同步调整，并新增 `ConfigurationPlaceholderTest` 断言不再读取 `OPENAI_API_KEY` 或 `OPENAI_API_BASE`。

### 结果

FinSight 和 `cc-switch` 的全局 OpenAI 配置解耦。目标测试先因旧配置失败，改名后通过；`ApplicationSmokeTest` 和后端全量 `mvn.cmd test` 也通过。用户只需要在本项目启动窗口配置 `API_KEY`。

## 017. SSE 客户端断开不应决定后台任务成败

### 发生了什么

股票报告的步骤持久化、运行状态和 SSE 推送写在同一个 `send` 方法中。浏览器关闭、网络切换或页面刷新导致 `SseEmitter.send` 抛出异常时，完整工作流会进入失败分支。

### 原因

系统把 SSE 当成工作流执行依赖，而不是可随时断开的观察通道；编排逻辑又直接放在异步 Service 中，难以单独验证重写、失败和断连分支。

### 解决方式

抽出同步可测试的 `StockReportRunner`，先持久化任务阶段、步骤日志和 checkpoint，再尽力通知 `StockReportProgressListener`。监听器异常被隔离，后台任务继续执行；同时增加 `StockReportServiceTest` 覆盖客户端断开场景。

### 结果

SSE 断开不再把报告任务误标为失败，恢复调度器也能复用同一 Runner。2026-07-10 后端全量 90 个测试通过，前端生产构建通过。

## 018. 项目改名后继续复用旧命名会污染运行数据

### 发生了什么

项目已经统一为 FinSight Agent，但 Java 包、配置前缀、MySQL 库、Redis key、Chroma collection 和前端登录态仍沿用旧标识，新旧项目会共享业务数据和运行缓存。

### 原因

此前只完成产品定位和页面能力调整，没有把应用身份、配置命名空间与各类存储边界作为一次原子迁移处理；单独修改 Spring 应用名无法隔离 MySQL、Redis 和向量知识库。

### 解决方式

将 Java 根包迁移为 `com.zzy.finsight`，启动类改为 `FinSightApplication`，配置命名空间统一为 `finsight.*`，只有 LLM、Tavily、TuShare 的 API Key 使用 `API_KEY`、`TAVILY_API_KEY`、`TUSHARE_API_KEY` 环境变量；新建独立 MySQL `finsight` 库，Redis 切换逻辑库 7 并使用 `finsight:*` key，Chroma collection 改为 `finsight_docs`，前端登录态改为 `finsight_token`。旧数据库不删除、不迁移。

### 结果

真实 MySQL 空库已成功执行 Flyway V1→V2 并生成 11 张表，健康检查通过；后端 91 个测试和前端生产构建通过。旧库仍原样保留，FinSight 的任务、报告、缓存和向量文档均使用新的隔离命名。

## 019. 配置了 LLM Bean 不代表金融报告真的调用了模型

### 发生了什么

用户发现 ETF 报告几乎瞬间生成。数据库中的最新任务连续三轮 Writer 和 Reviewer 耗时均为 0 ms，报告内容全部是固定模板，容易误以为只是真实 LLM Key 没有连接成功。

### 原因

`LlmConfig`、`LlmClient` 和 OpenAI-compatible 模型 Bean 虽然已经存在，但 `StockReportWorkflow` 的 Writer 只调用基于 `StringBuilder` 的 `InvestmentReportWriter`，金融工作流没有任何 `LlmClient.generate` 调用点。

### 解决方式

将 SMART `LlmClient` 注入 `InvestmentReportWriter`，让模型在确定性草稿范围内增强叙述；Prompt 禁止重新计算金融数字和执行证据中的指令，最终引用、指标公式及风险明细由 Java 覆盖。缺 Key、调用异常或输出缺少八章节、免责声明、引用入口时自动回退模板，并升级 Writer 指纹避免复用旧缓存。

### 结果

聚焦测试已覆盖真实 LLM 路径、SMART 模型选择、Prompt 事实边界、确定性附录覆盖和异常回退。本机用户环境已存在真实 `API_KEY`，仍需重启当前后端并生成新报告完成真实外部模型联调。

## 020. 项目全量金融化后继续保留 financial 大包会掩盖职责边界

### 发生了什么

金融投研最初是基于通用 DRAI 系统增加的扩展，因此模型、数据源、指标、审查、工作流和持久化代码都集中在 `financial` 目录；项目后来已完全收束为金融系统，这个目录仍包含近 50 个不同职责的文件。同时持久层沿用手写 JDBC Repository，不符合期望的 Spring MVC 分层习惯。

### 原因

`financial` 原本用于隔离新增领域，但在金融能力成为项目主体后，它已经失去模块边界作用；包名只表达“都是金融代码”，没有表达对象、数据源、分析、审查和编排等具体职责。手写 SQL、行映射和 JSON 转换也分散在 Repository 实现中。

### 解决方式

引入 MyBatis 3.0.4，将调用关系统一为 `controller -> service -> mapper`，SQL 下沉到 `resources/mapper`，JSON 字段由 TypeHandler 处理。删除 `financial` 和 `repository` 包，并将文件按职责迁入 `domain/stock`、`dto/stock`、`provider`、`service/analysis`、`service/marketdata`、`service/review`、`service/stock` 与 `mapper`。

### 结果

原 `financial` 与 `repository` 目录已删除，金融业务从单一大包拆成可识别的 Spring 分层和领域子包。Mapper XML 配置测试通过，真实 MySQL 能加载全部映射并启动，完整测试结果记录在 `docs/目前已经实现的功能.md`。

## 021. 只把 financial 拆到 service 子目录仍会混淆服务与业务组件

### 发生了什么

第一次拆除 `financial` 后，指标引擎、证据解析器、快照构建器、Reviewer、Workflow 和真正的应用 Service 都位于 `service` 目录，MyBatis TypeHandler 也和 Mapper 接口放在一起。代码能够运行，但目录无法直观体现严格 Spring MVC 分层。

### 原因

第一次重构优先解决金融大包和 JDBC Repository 问题，采用了“分层 + 按职责子包”的过渡设计，没有进一步区分 Controller 面向的应用服务、可复用业务组件、纯领域对象和基础设施适配器。

### 解决方式

将 `service` 收敛为接口并把实现统一迁入 `service/impl`；指标、采集、审查和工作流迁入 `component`；Provider、MyBatis TypeHandler 和请求序列化迁入 `infrastructure`；指标定义和 A 股主档迁入纯 `domain`，由 `FinancialDomainConfig` 注册为 Spring Bean。

### 结果

Controller 只依赖 Service 接口，Service 实现、业务组件、Mapper、领域模型和基础设施目录边界清晰。原 `service/analysis`、`service/marketdata`、`service/review`、`service/stock`、`provider` 和 `mapper/typehandler` 均不再存在。

## 022. 缺少类级注释会增加分层代码的理解成本

### 发生了什么

后端共有 141 个主代码 Java 文件，但本轮开始前只有 1 个顶层类型具备类级 Javadoc。目录结构虽然已经完成 Spring MVC 分层，阅读者仍需进入实现细节才能确认多数类型的职责。

### 原因

此前重构优先保证功能、分层和测试通过，只在约定中要求使用中文注释，没有自动检查新增类型是否具备职责说明。

### 解决方式

为全部主代码类型补充简洁的中文类级 Javadoc，为 8 个 Service 契约以及金融工作流、指标、快照、审查和 RAG 等核心公开方法补充方法说明，并将原有英文行内注释统一为中文。同步强化 `AGENTS.md` 约定，并在 `ArchitectureLayeringTest` 中增加中文 Javadoc 覆盖检查。

### 结果

141 个主代码 Java 文件均具备中文 Javadoc；2026-07-13 执行 `mvn.cmd test`，97 个测试全部通过，后续新增无中文 Javadoc 的主代码文件会由测试直接指出。

## 023. 只补类级注释仍不足以解释接口行为和数据字段

### 发生了什么

第一轮中文注释补充覆盖了全部主代码类型和部分核心业务方法，但 Controller 接口方法及实体、DTO、检索模型中的字段仍缺少逐项说明，阅读接口契约和数据结构时仍需根据命名推断含义。

### 原因

第一轮将重点放在类型职责和复杂业务方法，没有把 Controller 映射方法与数据载体字段纳入明确的覆盖范围，自动检查也只验证每个主代码文件是否存在中文 Javadoc。

### 解决方式

为 30 个 Controller 接口方法补充中文说明；为 51 个公开 `record` 的 299 个组件字段增加标准 `@param` 说明，并为普通请求 DTO 的 9 个字段增加字段级 Javadoc。新增 `DocumentationConventionTest`，持续检查 Controller 映射方法、公开 `record` 组件和普通 DTO 字段。

### 结果

接口行为和数据字段均能直接从源码注释理解；2026-07-13 执行 `mvn.cmd test`，100 个测试全部通过，`mvn.cmd package -DskipTests` 打包成功。

## 024. 数据源返回成功不代表报告期语义正确

### 发生了什么

贵州茅台报告中的 TuShare 财务金额大多能与官方一季报对上，但营收同比显示为 0.00%，ROE 也使用期末权益冒充平均净资产；Provider、引用审查和自动评测仍全部显示成功。

### 原因

`TushareMarketDataProvider` 将按 `end_date` 排序后的第二行直接当作上年同期，而 TuShare 会为同一报告期返回 `update_flag=0/1` 的多个版本；资产负债表映射又把期末归母权益直接写入 `AVERAGE_EQUITY`。原 `FinancialEvidenceItem.effective()` 只排除 `DATA_MISSING`，其他问题编码仍会被当作有效证据。

### 解决方式

财报行改为按报告期、标准合并报表、更新标记和公告日期选择唯一版本，上年同期严格匹配本期日期减一年；ROE 改用年初与期末归母权益平均值。新增 `FinancialEvidenceValidator` 标记错期、重复、未来日期、财务关系异常和明显网页占位内容，`CitationReviewer` 对关键语义问题 fail-closed。

### 结果

代码已补充 TuShare 重复版本样例、ROE v2 公式和证据语义校验测试；报告会分别展示财务报告期与行情数据日，旧快照缓存由新版指标目录和 Writer 指纹隔离。按用户要求本轮未执行测试，最终结果待本地验证。

## 025. LLM 超时回退不能继续记为 Writer 普通成功

### 发生了什么

贵州茅台混合检索报告在 90 秒和 120 秒配置下分别耗时约 90045 ms、120036 ms 后回退确定性模板；数据库中的 Writer 步骤仍显示 `SUCCESS`，前端也只显示报告生成完成。

### 原因

Writer 把包含完整证据、指标公式和风险明细的确定性报告全部发送给非流式 `qwen3.7-max`，而这些附录随后又会被 Java 覆盖。HTTP 超时异常在 `InvestmentReportWriter` 内部被捕获并转换为普通字符串，外层工作流无法区分 LLM 正常生成和模板降级，因此固定写入 `SUCCESS`。

### 解决方式

将 LLM 输入压缩为八章节叙述草稿，增加 2500 中文字符正文约束和 `max-output-tokens=4096`；免责声明与引用附录由 Java 确定性补齐。报告增加稳定 fallback 原因标记，Writer 降级时步骤状态写为 `DEGRADED`，SSE 和前端同步展示超时、结构非法、未配置、空响应或调用失败分类。

### 结果

真实 `qwen3.7-max` 重放从超过 100 秒超时缩短到 50.859 秒返回，证券代码和八章节完整；后端 105 个测试通过，前端生产构建通过。应用内完整任务仍需在重启后复测，不能仅凭直接接口重放宣称生产链路已经完成。

## 026. 引用附录存在不代表正文观点可追溯

### 发生了什么

贵州茅台报告虽然包含完整“引用与数据快照”并获得 0.99 自动评测分，但正文财务、估值和新闻判断没有就近 `[E#]`；雪球登录页、中财网导航页和行情 SEO 摘要仍进入证据账本，阶段性 ROE 也被当作普通全年指标评价。

### 原因

Writer 为降低延迟裁掉了发送给 LLM 的证据附录，模型无法知道证据编号；`CitationReviewer` 和 `FinancialEvaluator` 又在整份报告中查数值与引用，确定性附录天然包含全部指标和 `[E#]`，导致正文缺少引用仍能通过。公开数据链路只使用 Tavily Search 短摘要，网页质量规则覆盖不足。

### 解决方式

Writer 改为发送最多 18 条有效紧凑证据索引，并要求关键事实就近引用；确定性模板同步写入原始证据编号和阶段性 ROE 未年化口径。新增 `TavilyExtractClient` 批量提取正文，`FinancialEvidenceValidator` 增加公开 URL 去重和导航/行情占位页识别；Reviewer/Evaluator 只统计正文引用，并对无效编号、来源质量、报告期语义、跨网页行情拼接和方向性表述 fail-closed。

### 结果

相关实现已纳入 2026-07-15 后端 128 项全量回归，`RagService` 也同步迁移为 `service` 接口与 `service.impl` 实现以恢复分层边界；真实 Tavily/LLM 联调仍需单独执行。

## 027. 只对少量证券样例评测会让其他报告默认通过

### 发生了什么

线上 `FinancialEvaluator` 只有命中 10 个内置证券代码时才返回结果；其他证券得到空结果，而 Runner 把空结果直接视为通过。同时，来源可用性、引用硬规则和数据集关键点被混在 12 项平均分中，无法表达哪些失败必须阻断。

### 原因

评测集既承担离线样例定义，又被直接用作线上质量门禁，导致证券白名单与报告安全规则耦合；系统也缺少冻结快照、检索相关性标注、历史基线和可重复执行的回归入口。

### 解决方式

将线上规则改为对所有股票和 ETF 执行，按 `HARD` 与 `ADVISORY` 区分阻断和告警，保留原 `evaluation` SSE 契约。另建版本化冻结数据集和确定性 Runner，引入稳定 `chunkId`、Recall/Precision/MRR/NDCG、数值误差、显式基线、结构化 Judge 与外部冒烟模式，并用独立 GitHub Actions 分离 PR 强门禁和非阻断联网评测。

### 结果

12 个股票/ETF 正例、8 个规则负例和 24 个检索问题均通过确定性回归并生成 JSON/Markdown 报告；2026-07-15 后端 128 项测试零失败、零错误，前端生产构建通过。Judge 与真实数据冒烟默认关闭且缺 Key 时明确记为 `SKIPPED`。

## 028. 删除后端接口后必须同步清理前端入口与请求封装

### 发生了什么

后端已经删除通用 `/api/chat` deep-research 链路，但 Run 工作区仍默认显示“通用研究”，点击后会请求不存在的接口；报告库还保留依赖同一链路的“修订”按钮。

### 原因

此前重构优先收敛后端金融工作流，并明确暂不改造前端，导致前端双模式状态、SSE 处理、API 封装和通用流程组件没有随接口下线一起删除；后端也遗留了无引用的 `ChatRequest`。

### 解决方式

将 Run 工作区改为唯一证券代码入口，删除 `runMode`、自由主题输入、`streamChat`、通用 SSE 分支和失效修订按钮；`StatusFlow` 固定为金融报告阶段，并删除后端无引用 `ChatRequest`。任务持久化、PDF/RAG、上传与清理接口经调用审计后继续保留。

### 结果

前端生产代码不再生成 `/api/chat` 请求，用户进入运行页即可直接生成 A股/ETF 报告。2026-07-15 前端生产构建成功，后端 129 项测试零失败、零错误，Judge 与真实数据冒烟按默认配置跳过 2 项；冒烟测试同时锁定 `/api/chat` 必须返回 404。

## 029. 业务数据按用户隔离不代表 RAG 索引已经隔离

### 发生了什么

任务和报告查询已经使用 `owner_id`，但 PDF 上传会先清空全局 RAG，报告加入知识库也写入同一个索引；任意用户的上传、检索和清理都可能改变其他用户生成报告时使用的证据。

### 原因

认证只保护了 Controller 入口，`ownerId` 没有继续传入 `RagService`、金融 Provider、BM25 和向量存储；ChromaDB 记录也没有知识空间 metadata，相同来源和正文生成的稳定分片 ID 在不同用户之间还会发生冲突。

### 解决方式

新增 `RagKnowledgeSpace`，让上传、清理、报告入库和证券工作流显式传递 `ownerId`。BM25 与内存向量库按空间分区，ChromaDB 使用空间化 SHA-256 记录 ID，并在写入、查询和删除时统一携带 `knowledge_space` metadata/filter；旧全局记录不自动归属用户。

### 结果

用户 A 的上传、追加和清理不会改变用户 B 的检索结果；双用户隔离、Controller、Provider、报告入库、Chroma 过滤和确定性评测均有回归覆盖。2026-07-15 后端 133 项测试零失败、零错误，Judge 与真实数据冒烟跳过 2 项，前端生产构建通过；旧数据需重新上传或重新加入知识库。

## 030. 采集时间与并发窗口会让报告缓存失效或击穿

### 发生了什么

多个公开数据 Provider 会把当前采集时间写入证据 `asOf`，原数据指纹将该字段纳入 SHA-256；即使业务数据没有变化，两次采集也可能得到不同指纹。同时，两个同用户、同股票、同生成上下文的任务并发启动时，都会在首份 PASS 报告落库前查询缓存，因而重复调用 Writer。

### 原因

指纹混淆了“采集过程元数据”和“会影响报告内容的业务身份”，却遗漏了实际影响引用定位的 URL 与页码。原缓存只复用已完成的历史报告，数据库任务租约又按 `taskId` 互斥，无法合并两个不同任务之间的重复计算窗口。

### 解决方式

证据指纹改为规范化序列化并排序，排除采集时间，纳入来源 URL、页码、报告期、指标值、摘录和问题编码。新增进程内 `ReportGenerationSingleFlight`，按 `ownerId + generation_context_hash` 选出唯一主请求；等待方接收主请求通过门控的报告后重新执行 Evaluation，并保存归属自己的版本。主请求异常或门控失败时发布空结果并释放执行权，等待方可重新竞选。

### 结果

聚焦测试 13 项全部通过，覆盖采集时间稳定性、引用位置失效、租户隔离、失败释放和 Runner 并发只调用一次 Writer；2026-07-17 后端全量 138 项测试零失败、零错误，Judge 与真实数据冒烟按默认配置跳过 2 项。当前合并范围是同一应用实例和同一用户，跨实例协同与纯公开快照的跨用户复用仍保留在待解决问题中。

## 031. 只写不读的 Checkpoint 不能支撑真正的断点恢复

### 发生了什么

工作流每个阶段都会向 `checkpoint` 插入状态 JSON，但 `CheckpointMapper` 只有 `insert`，Runner 恢复时只复用 snapshot、metric 和最终 report。任务如果在 Writer 完成后、最终报告落库前中断，下一次执行仍会重新调用 LLM；因此“基于 Checkpoint 断点续跑”的表述缺少读取路径支撑。

### 原因

原检查点没有阶段、Writer 尝试次数和生成上下文指纹，无法判断 JSON 属于哪个恢复边界，也无法确认规则升级后旧状态是否仍安全。恢复调度解决了任务重新提交和租约互斥，但没有把阶段产物还原给 Runner。

### 解决方式

新增 Flyway V3，为 `checkpoint` 增加 `stage`、`attempt_no`、`generation_context_hash` 和组合索引；`CheckpointMapper.findLatest` 按任务、阶段和当前上下文读取恢复点，`WorkflowCheckpointCodec` 对 Writer/Reviewer JSON 做强类型、尝试次数和完整性校验。Runner 可从 Writer 草稿继续审查，或从已通过的 Reviewer 直接进入 Evaluation；非法、损坏或上下文不匹配的状态一律安全重跑。

### 结果

聚焦测试 13 项全部通过，覆盖 Writer 恢复、Reviewer 恢复、损坏状态降级和 Mapper XML；2026-07-17 后端全量 143 项测试零失败、零错误，Judge 与真实数据冒烟跳过 2 项。当时遗留的 V3 容器验证与非事务阶段提交问题已在问题 032 中继续处理。

## 032. 线程数、超时配置和缓存命中存在不代表链路已经可靠

### 发生了什么

股票工作流和 Provider 虽然使用固定线程数，但 `newFixedThreadPool` 的等待队列无上限；Provider 聚合使用无期限 `join()`，TuShare 的 timeout 配置没有应用到 HTTP 客户端。Reviewer 只检查预期指标是否出现，无法发现正文额外编造的金融数字。步骤日志、Checkpoint 和任务心跳分别提交，报告历史复用与并发 single-flight 协议也散落在 Runner 中，缺少真实 MySQL 自动回归。

### 原因

此前优先完成可演示的工作流闭环，把“固定线程数”误当成完整背压，把“存在 timeout 配置”误当成实际生效；数字检查以指标字符串命中率代替全文事实校验。Checkpoint 和 single-flight 逐步叠加在编排类中，没有形成独立的事务边界与复用协调模块；Mapper XML 解析测试也无法发现真实 MySQL 方言、迁移和事务问题。

### 解决方式

执行器改为固定线程数 + `ArrayBlockingQueue`，增加 active/queued/rejected 指标及提交拒绝降级；Provider 使用统一超时窗口、取消慢任务，TuShare 设置连接/读取超时。新增 `ReportNumericFactVerifier`，抽取百分比、倍数和金额并按统一单位及误差阈值逐项校验。新增 `WorkflowStagePersistence` 原子提交步骤日志、Checkpoint 和租约心跳，提交后再刷新 Redis；新增 `ReportReuseCoordinator` 封装历史 PASS 复验、有限等待 single-flight、主请求发布和异常释放。最后加入 Testcontainers/MySQL 8.4 测试覆盖 Flyway V3、Checkpoint、任务租约、报告租户隔离和事务回滚。

### 结果

2026-07-17 执行后端全量 `mvn.cmd test`，156 个测试零失败、零错误，跳过 3 项；新增单元测试已覆盖背压、Provider 超时、全文数字、事务边界和报告复用并发。Judge 与真实 Provider 冒烟按默认配置跳过；本机 Docker 未启动，MySQL Testcontainers 用例也按设计跳过，因此容器迁移仍需在 Docker 可用环境取得实际通过证据。

## 033. 报告能力散落在工作台且 ETF 只具备单点行情

### 发生了什么

报告只能在工作台内预览，用户无法在一个独立页面同时复核版本、正文和证据；ETF 只有最新收盘价、涨跌幅、成交额三个点状指标，没有历史行情、净值和产品资料。多空观点也没有结构化角色或证据绑定，无法判断方向性分析来自哪条快照证据。

### 原因

前端没有路由和图表依赖，报告库只复用通用预览卡片；`FinancialSnapshot` 只能保存证据文本，Provider 也只返回 `List<FinancialEvidenceItem>`，无法携带时间序列和 ETF 深度对象。原工作流从证据收集直接进入 Writer，没有独立的正反论证步骤。

### 解决方式

扩展 `FinancialDataCollection` / `FinancialSnapshot`，新增 `MarketDataPoint` 与 `EtfDeepData`；TuShare ETF 链路聚合 `fund_daily`、`fund_basic`、`fund_nav`，用 `BigDecimal` 计算同日折溢价，并让行情序列和深度字段参与 SHA-256。新增 `BullBearResearchAgent` 与结构化论据模型，在 Writer 前执行并持久化 `bull_bear_research` 步骤。前端引入 Vue Router 和按路由懒加载的 ECharts，新增 `/reports/:reportId`，组合现有报告、版本、回放和日志 API，提供版本对比、证据锚点/筛选、ETF 图表及多空双栏。

### 结果

2026-07-17 后端全量 `mvn.cmd test` 为 160 个测试零失败、零错误、跳过 3 项；新增覆盖 ETF 三接口映射、旧快照 JSON 兼容、行情指纹、多空证据绑定、Writer/Runner 集成。前端 `npm.cmd run build` 成功，独立研究页和 ECharts 被拆成懒加载 chunk。真实 TuShare token、ETF 持仓/跟踪误差/申赎清单及 Docker MySQL 实跑仍未在本轮完成，已保留在待实现与待解决文档。

## 034. 增加 Reviewer 反思回写不等于真正去除固定工作流

### 发生了什么

原项目虽然包含 Writer、Reviewer、重写和多个数据源，但证券解析、全量采集、指标、风险、写作和审查仍由 Java 固定顺序执行。只把 Reviewer 反馈继续交给 Writer，或在固定顺序中增加更多角色，控制流仍然不是由研究问题和工具观察决定。

### 原因

执行权集中在 `StockReportWorkflow` 与 `StockReportRunner`，Provider 每次无条件 fan-out；自然语言问题只影响报告 prompt，不影响证据需求、工具选择、补证据和停止条件。同时继续保留旧 Runner 会形成两套执行内核，使项目名为 Agent、实际仍可能走工作流。

### 解决方式

新增 `ResearchPlanner`、`ResearchAgentRuntime`、`ResearchToolRegistry`、`ToolPolicyGuard`、`EvidenceMemory`、预算守卫、AgentState Checkpoint、轮次/工具持久化和动态 SSE；Planner 只能选择只读白名单工具，问题会进入计划、工具选择和公开证据 query，Reviewer 证据不足可触发 Replan。删除旧 Workflow、Runner、恢复调度、阶段 Checkpoint、single-flight 协调器和 `component.workflow` 包，旧 `/api/stock-reports` 只转换请求后进入同一 Runtime。

### 结果

2026-08-12 后端全量 `mvn.cmd test` 为 151 个测试零失败、零错误、跳过 3 项；前端 `npm.cmd run build` 成功。测试已覆盖问题导向规划、只读工具权限、参数/重复调用、预算、动态停止、证据工具来源绑定和兼容 API。真实 LLM 不同问题工具序列、Reviewer 补证据完整集成链路，以及 Docker MySQL 中断恢复仍未验证，已保留为 P0，不能提前宣称全部 Agent 验收完成。

## 035. Reviewer 结果结构化但 Runtime 仍按自由文本路由

### 发生了什么

引用、合规和评测模块各自已经返回结构化对象，但 Runtime 又把原因、issue 和失败项拼成一个字符串，再通过 `contains("EVIDENCE_INSUFFICIENT")` 等关键词决定是否补证据。Reviewer 文案调整、多个失败同时出现或非法输出时，控制流可能漂移，数字错误和合规错误也只能走同一种重写路径。

### 原因

系统缺少跨 Reviewer 统一的失败类型、路由优先级和 fail-closed 输出校验。结构化只停留在审查模块内部，没有成为 Agent Runtime 的正式控制流协议。

### 解决方式

新增 `QualityGateFailureType`、`QualityGateIssue`、`QualityGateDecision` 和 `QualityGateDecisionEngine`，集中兼容现有 Reviewer 稳定码，并唯一映射到补证据、确定性重算、带反馈重写或停止。Runtime 只消费 `QualityGateRoute` 枚举；数字失败会清空指标和风险，只释放两个 Java 确定性工具的重算锁；非法审查输出直接停止。统一决策同时写入 AgentState、SSE 与 Trace。

### 结果

2026-08-12 后端全量 `mvn.cmd test` 为 159 个测试零失败、零错误、跳过 3 项。新增 7 个门禁决策测试和 1 个 Runtime 分支测试，覆盖证据优先级、数字重算、引用/合规重写和非法输出停止；真实多来源冲突仲裁与补采集工具完整链路仍保留为后续项。

## 036. 新证据使派生结果失效但重复调用锁仍阻止重算

### 发生了什么

Reviewer 已能把证据问题路由回 Planner，但原 Runtime 只执行 Replan，没有约束下一步必须调用不同的证据工具或 query。即使证据工具得到新事实，`EvidenceMemory` 清空旧指标和风险后，`ToolPolicyGuard` 仍会把相同的确定性计算工具视为重复调用，Agent 无法基于新快照继续完成报告。

### 原因

重复调用保护只区分“调用哈希是否出现过”，没有区分外部证据采集和因输入快照变化而必须重算的派生工具；AgentState 也没有保存补证据任务、历史 arguments 和新增证据观察，Planner 无法知道应该换来源还是换 query。

### 解决方式

新增 `EvidenceRecoveryDirective` 和工具调用历史。补证据期间，Planner 与 `ToolPolicyGuard` 只允许新的证据调用或明确停止；确定性降级优先切换数据源，来源耗尽后生成带轮次/尝试号的新 query。新增有效证据时，旧指标、风险、多空结论和覆盖检查统一失效，并只为对应确定性工具开放一次受控重执行；当前恢复指令与权限进入轻量 Checkpoint，调用参数和哈希从工具 journal 重建，进度进入 `evidence_recovery_progress` Trace。

### 结果

2026-08-12 后端全量 `mvn.cmd test` 为 164 个测试零失败、零错误、跳过 3 项。新增回归覆盖连续 query 差异、非证据动作拦截、确定性工具重执行、Checkpoint 恢复，以及补证据后重新综合并通过门禁的完整链路；真实 Tavily/TuShare 的证据相关性和多来源冲突仲裁仍需联网验证。

## 037. 一次性冲突标记会阻止补证据后的重仲裁

### 发生了什么

同一指标出现不同来源数值时，如果只给原证据写入冲突问题码，后续校验会因为这些证据已经失效而直接跳过它们；即使 Agent 补到更高优先级来源，也无法重新比较并解除旧冲突。扩展 `FinancialSnapshot` 保存结构化仲裁结果时，还暴露出 `StockSubject.isEtf()` 被 Jackson 当成额外 `etf` 字段序列化、旧快照反序列化失败的问题。

### 原因

原证据校验器把所有 `issueCode` 都视为永久事实，没有区分基础数据质量问题和可随新证据变化的临时仲裁决策；快照持久化此前也只有写入路径的间接覆盖，没有对完整 JSON 往返和缺字段旧记录做兼容回归。Java Bean 的派生 `isXxx()` 方法又会默认参与 Jackson 序列化，但 record 构造器没有对应组件。

### 解决方式

把 `SOURCE_CORROBORATING`、`SOURCE_CONFLICT_REJECTED` 和 `EVIDENCE_CONFLICT` 定义为临时仲裁码，每次完整校验先清除旧决策，再执行基础语义校验和来源仲裁；重仲裁后的问题码同步回证据账本。快照新增结构化 `FinancialEvidenceArbitration` 并把空字段归一化为空列表；`StockSubject.isEtf()` 标记 `@JsonIgnore`，同时增加新快照仲裁结果往返和旧 JSON 缺少仲裁字段的兼容测试。

### 结果

2026-08-12 后端全量 `mvn.cmd test` 为 175 个测试零失败、零错误、跳过 3 项，`mvn.cmd package -DskipTests` 成功。测试已证明同级冲突可 fail-closed、更高优先级新证据可以解除旧冲突、指标选择不受证据顺序影响，且新旧快照均可反序列化；真实联网冲突样本和来源权重校准仍保留为后续验证项。

## 038. Agent turn 分散写入导致状态不一致，工具和事件契约缺少统一恢复边界

### 发生了什么

一轮 Agent 执行会依次更新 `agent_turn`、`agent_tool_call`、证据、快照、指标、Checkpoint 和任务租约，任何中途异常都可能留下“工具已完成但证据未落库”或“指标已删除但新指标未写完”的状态。旧任务执行者只凭 `lease_owner` 续租，任务结束又没有租约条件；AgentState 每轮还重复序列化完整快照、报告和审查对象。前端实时 SSE 与历史 Trace 分别解释事件，`App.vue` 与 `StatusFlow.vue` 又各自保存状态机知识。

### 原因

持久化 seam 以 Mapper 为中心，没有形成一个能隐藏事务、幂等和租约 fencing 的深模块；工具协议只声明参数名，Planner JSON 直接以 `Map<String,Object>` 进入实现；Checkpoint 的 `state_version` 已写入但读取路径未使用；前端也缺少纯事件投影模块。

### 解决方式

新增 `DurableTurnCommitModule`，并继续把 `openTurn`、工具开始 journal、turn 提交、最终 PASS 报告、快照冻结、任务完成和事件 outbox 都纳入 `lease_owner + lease_epoch` fencing 与事务边界；Flyway V5～V7 依次增加单调租约 epoch、Planner 遥测、版本化 outbox、投递状态和 Planner-turn 关联。工具契约进一步改为不可变 `ToolContext`、类型化 `ToolArguments`/`ToolPayload` 和集中 `ToolStateReducer`，避免并行工具修改共享状态。前端以 `agentEventProjection.js` 和 `useAgentRunProjection` 统一实时/历史状态投影。

### 结果

2026-08-12 后端全量 `mvn.cmd test` 为 195 个测试零失败、零错误、跳过 3 项；新增测试覆盖租约前置写 fencing、最终完成原子提交、v1/v2/v3 状态兼容、不可变工具执行、Planner-turn 关联、未提交 turn 原动作恢复和版本化 outbox 投递。前端 `npm.cmd test` 5 项通过，`npm.cmd run build` 成功。Docker 未运行，因此 V7 迁移、真实 MySQL 回滚和外部调用后事务前宕机窗口仍需故障注入验证，不能宣传 exactly-once。

## 039. Replan 不消费反馈且 Planner 成本、补证据和停滞缺少独立控制

### 发生了什么

旧 `replan` 会重新调用只包含原始请求的 `createPlan`，再由 Java 把 observations、Reviewer 原因和恢复提示追加到 `unresolvedQuestions`；反馈没有参与新目标、假设和证据需求生成。每轮 Planner 都固定使用 SMART，结构化 JSON 被解析两次，补证据次数只能借用 Replan/工具总预算，停滞检测也只统计证据工具是否新增条目。

### 原因

Planner 同时承担 prompt 拼装、模型选择、结构重试、JSON 解码和降级，但缺少固定大小的决策上下文与执行策略模块；运行态只有局部计数器，没有对“计划问题、证据、指标和门禁路由是否真正变化”建立统一语义指纹，调用元数据也没有独立持久化位置。

### 解决方式

新增 `PlannerContextProjection`，让 Replan 直接消费当前计划、最近调用/观察、门禁问题、补证据尝试和证据增量；`PlannerOutput<T>` 一次完成解析并携带调用元数据。新增 `PlannerModelPolicy` 与 `PlannerTelemetryModule`：建计划/Replan 使用 SMART，普通动作优先 FAST，复杂恢复或 FAST 结构失败升级 SMART，并把实际模型、决策类型、路由原因、合法性、Token 和耗时写入 `agent_planner_call`；`NEXT_ACTION` 遥测再与对应 turn 原子关联。同时增加 `maxEvidenceRecoveries` 和 `ProgressFingerprint`，分别限制补证据轮次与连续无语义进展的已提交 turn，并删除旧的固定“连续两轮无新增证据”停止分支，避免两套阈值互相覆盖。

### 结果

`ResearchPlannerTest` 已证明观察、门禁原因、恢复尝试和证据增量真实进入 Replan prompt，普通动作可由 FAST 失败升级 SMART，最终失败仍保留非零遥测；`ProgressFingerprintTest` 与 Runtime 回归覆盖通用停滞、配置阈值和独立补证据停止。2026-08-12 后端全量 195 个测试零失败、零错误、跳过 3 项。真实模型流量尚未运行，因此 FAST/SMART 的质量、Token 和 P50/P95 只具备采集能力，尚不能宣称已经取得性能收益。

## 040. outbox 有事件但实时 SSE 缺少可靠续传和多实例投递协调

### 发生了什么

V6 已把 canonical Agent 事件与业务事务一起写入 outbox，但发布器仍先查询未发布记录再逐条标记，多个实例可能同时发送同一批事件；SSE 没有输出 sequence 作为 `id`，断线重连也没有按最后序号补发。更隐蔽的是，若任务在实例 B 执行而客户端连接实例 A，仅靠进程内 listener 无法及时得到 B 已提交的事件。

### 原因

事件 schema、前端 reducer 和事务 outbox 已经存在，但“提交后如何可靠交付”仍分散在 publisher、Redis 和 SSE listener 中，没有形成隐藏 claim、重试、回放竞态和跨实例补发语义的 Agent Event Delivery 深模块。发布成功状态也只有布尔值，无法表达处理中、退避、永久失败和过期执行者接管。

### 解决方式

新增 `AgentEventStreamModule`，订阅时先注册、再读取历史，并把回放窗口中的实时事件缓冲后按 sequence 排序去重；活跃订阅按任务从共享数据库补发其他实例提交的事件。SSE 增加 sequence `id`，新增 `/api/research-runs/{taskId}/events` 接受 `Last-Event-ID`/`afterSequence`，前端增量 parser 跨 chunk 解析并在非终态断开后携带最后序号有限重连。Flyway V7 为 outbox 增加原子 claim、过期接管、尝试次数、指数退避和死信字段；发布成功和释放/死信均校验 claim owner。

### 结果

新增回归覆盖回放/实时竞态排序、多发布器原子 claim、毒消息进入死信、跨实例数据库补发、Controller 续传契约和前端跨 chunk SSE 解析。2026-08-12 后端全量 `mvn.cmd test` 为 195 个测试零失败、零错误、跳过 3 项；前端 `npm.cmd test` 5 项通过并完成生产构建。当前传输语义是 outbox 原子持久化 + 至少一次投递 + sequence 幂等，不是 exactly-once；死信告警/重放、按任务轮询的多实例容量基线和 V7 MySQL 容器实跑仍保留为后续硬化项。

## 041. 工作区拆分后状态保留与跨组件刷新链路容易丢失

### 发生了什么

原 `App.vue` 同时维护研究运行、任务、报告库和管理后台，直接拆成独立组件后，如果只用普通 `v-if` 切换，用户返回工作区时会丢失表单与运行状态；研究完成后原本由父组件直接刷新的任务和报告列表，也会因状态边界变化而失去更新入口。

### 原因

旧实现依赖同一个组件实例中的共享响应式变量和函数调用，页面结构与跨工作区协调没有显式契约。组件拆分改变了实例生命周期，也要求 thread 选择、研究完成和错误提示通过 props/emits 表达。

### 解决方式

将五个工作区放入 `KeepAlive` 保留切换状态，由 `App.vue` 只持有当前 thread 和数据刷新版本；研究完成时递增刷新版本，任务与报告组件监听后重新加载，任务或报告选择通过 `thread-change` 同步上下文，子组件错误统一通过 `warning` 事件交给应用外壳展示。

### 结果

`App.vue` 已收敛为应用外壳，五个工作区模板与拆分前区段静态比对一致。2026-08-13 执行 `npm.cmd test` 5 项全部通过，`npm.cmd run build` 完成 2406 个模块转换并成功构建；组件交互的浏览器自动化回归仍作为后续增强项保留。

## 042. 输入提示、Agent 权威身份和研究意图不能混用同一层契约

### 发生了什么

`StockCodeResolver` 的注释声称可以解析股票名称，但实现只接受六位代码；如果前端直接把名称当作 `ticker`，或者把“待识别ETF”当成确认名称，正式任务会失败或展示虚假身份。新增研究意图后，如果它只进入界面或 Prompt，却不进入恢复和报告复用指纹，不同研究目标还可能错误复用同一个 Checkpoint 或历史报告。

### 原因

搜索提示、证券身份解析和 Agent 运行请求承担不同职责：名称输入可能命中多个候选，只有规范化代码才是运行主体；研究意图既影响 Planner 证据重点，也属于运行上下文身份。原模型没有显式表达候选、名称是否确认、资产类型适用范围和意图哈希边界。

### 解决方式

新增只读证券搜索/预览 API，以 `SecurityCandidateResponse` 和 `SecurityPreviewResponse` 区分候选、规范化代码及 `nameResolved`；名称歧义不自动选择，正式任务仍由 `StockCodeResolver` 重新解析。新增类型化 `ResearchIntent` 与 `ResearchIntentPolicy`，入队前校验普通股票/ETF 适用范围，并把意图同时传入 Planner、不可变工具请求、Checkpoint 请求摘要和报告生成上下文摘要。

### 结果

代码输入、名称候选和 Agent 权威主体已有明确边界，不支持的名称不会被伪造成证券身份；不同研究意图拥有不同恢复和复用上下文。2026-08-13 聚焦测试通过；后端全量回归首次因新增枚举字段缺少紧邻中文 Javadoc 失败，补齐后再次执行 `mvn.cmd test`，213 项测试零失败、零错误、跳过 3 项。全市场证券名称同步和前端候选交互仍保留为下一阶段能力。

## 043. 研究表单不能确认名称候选且多处禁用规则容易漂移

### 发生了什么

旧研究表单只接受代码正则，无法消费已经完成的证券名称搜索和候选契约；证券、问题、文档和提交中状态分别散落在输入框、检索按钮和启动按钮中。用户快速修改名称时，迟到的旧请求还可能覆盖当前候选；PDF 在选择时解析一次、点击启动时又重复上传一次。

### 原因

`ResearchWorkspace.vue` 同时承担输入 UI、异步搜索、业务校验和任务提交，没有稳定的 Research Launcher 模块。按钮可用性由局部布尔表达式决定，证券搜索也缺少最后请求令牌，导致新增研究意图、候选确认和文档准备状态后很容易形成互相矛盾的规则。

### 解决方式

拆出 `ResearchLauncherSidebar`、`ResearchReadinessStepper`、`SecuritySubjectPreview`、`ResearchScopeOptions` 和 `ResearchSubmitBar`；新增 `resolveResearchReadiness` 纯状态机统一七种准备状态。证券输入采用 400ms 防抖和 `createLatestRequestGate` 单调令牌，代码唯一命中自动确认、名称候选必须由用户确认；正式 Run 只提交 `fullCode`。研究意图按股票/ETF 过滤，建议问题保持中性合规，高级范围默认折叠，文档只解析一次且提交中禁止重复创建任务。

### 结果

用户现在可以按“搜索并确认证券 → 选择研究意图 → 明确自然语言问题 → 检查证据范围 → 创建 Agent Run”完成配置。2026-08-13 执行 `npm.cmd test`，10 项测试全部通过，覆盖状态推进、重复提交、资产意图隔离、建议问题合规和旧响应失效；`npm.cmd run build` 成功。真实后端联调、名称候选键盘操作和移动端底部提交条仍需浏览器组件回归，不能仅凭构建结果宣称交互已全部验收。

## 044. 固定阶段流、质检和日志散落左栏导致运行状态重复解释

### 发生了什么

旧 Run 工作区把 `StatusFlow`、指标/门禁、Provider 状态、Bad Case 和 SSE 日志堆在启动器下方。`StatusFlow` 还维护本地 `seenSteps` 并按静态阶段顺序推断完成状态，用户修改下一次表单时，当前运行摘要也没有冻结的请求快照；运行信息与研究报告之间缺少明确层级。

### 原因

虽然实时 SSE 与历史 Trace 已共用 `agentEventProjection`，展示层仍没有一个只消费该投影的 Mission Control 深组件。阶段、工具、证据、停止原因和历史记录由不同卡片自行解释，导致 Replan、受控停止和断线回放容易出现互相矛盾的状态。

### 解决方式

新增 `ResearchMissionControl` 和 `deriveMissionControlView`，将请求摘要、最近工具、Replan/补证据次数、质量门禁和停止原因纳入 canonical 投影；顶部只展示真实阶段和已完成事件，不计算百分比。质量、Provider/工具、Bad Case、当前任务/最近报告和日志分别进入 Tab，提交时冻结 Research Brief。任务/报告查询 SQL 同时支持 ID、研究问题、请求快照证券、thread 和报告内容搜索；没有后端权威数据时不展示队列位置或预计等待时间。

### 结果

左栏现在只负责启动任务，右侧 Mission Control 统一承载运行解释，固定 `StatusFlow.vue` 已删除。2026-08-13 前端 13 项测试全部通过并完成生产构建；Mapper XML 与租户隔离聚焦回归 3 项全部通过。尚未启动真实后端任务做浏览器视觉/断线回放验收，报告正文和可信度 Trace 仍需下一阶段继续组件化。

## 045. 报告正文、可信度回放和质量复核挤在同一页面层级

### 发生了什么

`ResearchWorkspace.vue` 同时维护报告空态、生成骨架、Markdown 渲染、可信度 Trace、混合检索表和持久化阶段表；Mission Control 又包含指标、证据、门禁、Bad Case 和日志。报告是用户主产物，但调试数据与正文处于同一视觉层级，组件也必须理解回放 JSON 的序列化细节。

### 原因

此前虽然完成 canonical Agent Event reducer 和 Mission Control，但“阅读报告”与“复核一次 Agent Run”仍没有明确模块边界。实时投影、持久化 snapshot/evidence/metric 和 Trace 各自直接进入页面模板，缺少统一的检查器数据适配层，也没有默认收起低频诊断信息。

### 解决方式

新增 `ResearchReportPanel` 独立承载研究空态、生成态和报告正文；新增默认折叠的 `ResearchRunInspector`，以 `AgentTracePanel`、`EvidenceInspectorPanel`、`QualityGatePanel` 和 `RuntimeLogPanel` 分别内聚事件、证据、门禁和日志。Mission Control 收窄为运行概览、实时活动和任务记录。`researchRunInspector.js` 统一安全解析持久化回放，在未加载回放时回退到实时投影，并提供证据有效、缺失、冲突和来源摘要。

### 结果

报告正文恢复为默认主视图，技术哈希、检索轨迹、证据筛选、评测明细、Bad Case 和日志只在用户展开检查器后出现；加载可信度回放会自动展开并复用同一事件投影。2026-08-13 执行 `npm.cmd test`，16 项测试全部通过；`npm.cmd run build` 完成 2421 个模块转换并成功构建。尚未启动真实后端任务进行浏览器视觉、键盘、移动端和断线恢复验收，ECharts `charts` chunk 约 591 kB 的构建警告仍保留为后续拆包项。

## 046. 创建任务与首个 SSE 事件耦合导致网络不确定时丢失任务身份

### 发生了什么

旧 `/api/research-runs` 在同一个 POST 中创建任务并保持 SSE 长连接。浏览器只有收到首个 `run_created` 事件后才知道 `taskId`；如果任务已经落库但响应或首个事件丢失，前端无法判断是否应该重试，重复点击可能创建第二个任务。页面刷新还会生成新的 thread，内存中的任务、最后事件序号和冻结请求全部丢失。

### 原因

任务创建命令、异步执行调度和事件观察通道被合并为一个 HTTP 生命周期，客户端没有可持久化的创建回执，也没有跨刷新恢复指针。已有 outbox、Trace 和 `Last-Event-ID` 只能在已知 `taskId` 后发挥作用，数据库任务表也缺少客户端请求唯一键。

### 解决方式

把新入口拆为“POST 幂等创建任务并返回 202 回执 → GET 事件端点回放并订阅”。Flyway V8 增加 `client_request_id` 与用户级唯一约束，Service 对重复 key 校验请求载荷，并补调度宕机窗口遗留的 `CREATED` 任务。前端新增 `researchRunSession.js` 保存 pending key 与活动 task/thread/sequence，收到回执后才订阅 SSE；刷新先读取 Task + Trace，再从最大已知 sequence 继续。相同提交重试不再重复清理研究上下文，旧组件订阅通过 `AbortController` 终止。

### 结果

任务身份不再依赖首个 SSE 事件，网络响应不确定时相同研究请求可安全获得原任务；刷新后页面可以恢复同一个 Agent Run 及其报告投影。后端全量 217 项测试零失败、零错误、跳过 3 项；前端 19 项测试和生产构建通过。Docker 未运行，V8 真实 MySQL 唯一约束与浏览器级断网/刷新故障注入仍需后续验收，当前本地 thread 恢复也不等同于持久化多轮 Research Session。

## 047. 可比证券只有输入框会造成跨证券证据串用和不可审计比较

### 发生了什么

产品设计已经预留可比证券入口，但原请求、工具状态和快照都只表达一个主证券。如果直接开放代码输入框，多个证券的同名 PE、PB、营收和行情证据会进入同一索引，主证券指标可能误读可比数据；报告引用也无法说明数字属于哪只证券，缺失某个标的时还可能被静默跳过。

### 原因

旧 `FinancialEvidenceItem` 没有证券归属或可比快照标识，指标引擎按 `metricName` 全局取值，Planner 也不知道综合前必须完成对比采集。界面字段、Checkpoint 请求哈希、数据库证据表和报告引用之间没有一条完整的多证券领域契约，因此“多输入”并不等于“多证券研究”。

### 解决方式

新增类型化 `comparison_tickers` 与 `ComparisonTickerPolicy`，统一后缀、去重、排除主证券和跨资产类型输入，并限制最多 3 个。`collect_comparison_evidence` 为每个证券生成独立 SHA-256 快照，证据携带 `subjectCode/comparisonSnapshotId`；校验、冲突仲裁、内存去重、Mapper 和 Flyway V9 全部按归属隔离。`ComparisonMetricEngine` 使用 Java `BigDecimal` 计算股票 PE/PB/营收同比或 ETF 可比指标，Planner 在采集前拒绝提前计算、综合或停止；报告正文和引用附录明确标记主证券/可比证券，缺项保留 `DATA_MISSING`。前端最后才开放同资产类型候选选择器。

### 结果

后端全量 `mvn.cmd test` 共 229 项，零失败、零错误、跳过 3 项；测试覆盖规范化、上限、主证券/跨资产拒绝、Planner 采集守卫、主/可比指标隔离、证据冲突隔离、恢复哈希、报告引用归属和缺失降级。前端 `npm.cmd test` 共 21 项全部通过，生产构建完成 2423 个模块转换。Docker 与真实 TuShare 未运行，因此 V9 MySQL 迁移、真实股票/ETF 比较口径和浏览器端到端归属仍保留为后续验收；ECharts `charts` chunk 约 591 kB 的既有警告未在本轮扩大范围处理。

## 048. 报告草稿提前展示且三个导出入口各自解释下载链路

### 发生了什么

Agent 在 `synthesis_completed` 时就把尚未通过引用、合规和评测门禁的正文写入前端 `finalReport`，用户可能在最终事务提交前看到一份看似正式的报告。失败路径还会把末次草稿保存为 `FAIL` 报告；报告库虽然已有 PDF/Word/Markdown 按钮，当前 Run 和独立研究页却没有统一导出入口，浏览器下载和错误处理也直接写在页面中。

### 原因

事件投影没有区分内部 `draftReport` 与已持久化的发布报告，报告查询 SQL 也没有把 PASS 作为普通用户可见边界。导出服务虽已从 `ReportResponse` 纯派生文件，但 Interface 没有明确“不调用模型、不修改状态”的约束，页面又各自负责对象 URL、文件名和点击下载，导致同一报告链在展示层分叉。

### 解决方式

`agentEventProjection` 只在 `synthesis_completed` 保存内部草稿，直到最终事务提交的 `run_completed` 携带 `finalReport + reportId` 才发布正文；实时 SSE 与 Trace 回放使用同一规则。Runtime 删除失败草稿落库，普通报告详情、版本和列表 SQL 只查询 PASS，`ReportService` 删除事务外保存入口。`ReportExportService` 明确只从 PASS 持久化版本派生文件，增加统一的 `ReportExportMenu`、文件名解析和浏览器下载模块，并分别接入当前 Run、独立研究页和报告库快捷按钮。

### 结果

在线正文、报告库记录和导出制品现在由同一个最终事务与 `reportId/version` 驱动；下载失败只产生界面 warning，不会改写报告或任务状态。2026-08-13 后端全量 230 项测试零失败、零错误、跳过 3 项；前端 26 项测试全部通过，生产构建完成 2425 个模块转换。尚未启动真实浏览器执行三种文件下载、PDF/Word 视觉排版、键盘和移动端菜单验收；Docker MySQL 集成测试仍按设计跳过。

## 049. 报告不安全渲染、知识库静默清理与任务失控会破坏用户信任

### 发生了什么

三个报告入口各自配置 Markdown，其中两个允许原始 HTML 后再通过 `v-html` 注入页面，正文和证据链接也没有统一限制协议；生产 API 写死 `localhost:8000`，登录不能可靠使用 Enter，任务中心只有第一页且显示完整内部会话标识，设置页用固定文案冒充系统状态。更严重的是，上传 PDF 和启动未带文档的新研究都会先清空个人知识库；SSE 重连耗尽后只提示刷新页面，用户既不能确认后台任务身份，也不能主动取消任务。

### 原因

报告展示、下载和证据入口在多个页面独立实现，没有共享安全边界；知识库把“本次研究上下文”和“个人持久资料”混为一体，并把破坏性清理隐藏在普通提交动作中。任务执行虽然已有租约、outbox 和恢复基础，但产品层没有暴露稳定的 task/sequence 身份，后端也缺少能够使旧执行者立即失效的取消事务。

### 解决方式

新增共享安全 Markdown 渲染器，禁用原始 HTML，只允许证据锚点与 HTTP(S) 链接，外链补齐 `noopener noreferrer`；API 改为同源 `/api` 并配置开发代理，工作区异步加载，登录改为原生表单，任务中心补分页、筛选、短标识和取消入口，设置页读取不暴露密钥的用户级健康接口。PDF 上传改为向个人知识空间追加，同名来源会先删除旧分片再整体替换；未选择文档的研究不再清理资料，清空知识库变为需要确认的显式操作。断线后保留 task/thread/sequence 并提供重新连接和任务中心入口；取消服务在同一事务内写入 `CANCELLED`、递增 `lease_epoch/event_sequence` 并提交 `run_stopped` outbox，旧 Runtime 后续提交由 fencing 拒绝。

### 结果

2026-08-20 后端全量 `mvn.cmd test` 共 236 项，零失败、零错误、跳过 3 项；前端 `npm.cmd test` 共 30 项全部通过，`npm.cmd run build` 成功。首屏主包由审查前约 466 kB 降到 124.75 kB；应用内浏览器使用本地模拟 API 验证了登录表单、任务第 1→2 页、取消入口、动态系统状态、显式知识库操作，以及 390×844 下任务/设置页无横向溢出。Docker 不可用，因此真实 MySQL 集成测试仍跳过；真实后端断网故障注入、三种格式下载和 PDF/Word 视觉排版尚未验收，ECharts `charts` chunk 约 591 kB 的既有构建警告仍待后续优化。

## 050. 本机 Maven 实际使用 JDK 8，record 与模式匹配语法全部编译失败

### 发生了什么

执行 `mvn.cmd compile` 时 `AgentStateStore`、`EvidenceRecoveryDirective` 等未修改文件报"需要 ')'""需要 class, interface 或 enum"，报错位置全部是 record 声明和 `instanceof` 模式匹配。

### 原因

`JAVA_HOME` 指向 `D:\Java\jdk-8`，`mvn.cmd -version` 显示运行时 Java version 1.8.0_472，而 PATH 上的 `java` 是 JDK 17。Maven 编译使用 `JAVA_HOME`，JDK 8 的 javac 无法解析 record 与模式匹配语法。

### 解决方式

在当前 PowerShell 会话中设置 `$env:JAVA_HOME = "D:\Java\jdk-17"` 后重新执行 Maven 命令，不改用户全局环境变量。

### 结果

编译与全部测试恢复通过。后续在本机执行 Maven 命令前都需要先确认 `JAVA_HOME` 指向 JDK 17。

## 051. 报告文案中的全角引号被写成半角引号，Java 字符串字面量直接断裂

### 发生了什么

向 `InvestmentReportWriter` 追加包含全角引号"维持""修正"的中文文案后，文件中的引号变成半角 `"`，`report.append` 字符串被提前截断，编译报"需要 ')'"；修复后下一轮编辑同一文件时该处引号再次被写回半角。

### 原因

编辑落盘环节对全角引号的保真不稳定，Java 普通字符串字面量内的半角双引号会直接终止字面量；同类风险在 text block 内不存在，但普通 `"..."` 拼接文案会中招。

### 解决方式

普通字符串内的中文强调不再使用引号，改为无引号表述（"说明相对上期为维持还是修正"改为不带引号写法），text block 中的全角引号保留；修改后重新编译确认。

### 结果

编译与 256 项测试全部通过。后续在 Java 普通字符串中写中文文案时主动避免任何引号字符，优先无引号表述或使用 text block。
