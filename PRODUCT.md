# FinSight

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

整理 A 股和 ETF 研究资料、核对年报解读或复查历史报告的人。典型任务是找到数字的出处，检查两期财报的比较口径是否一致。

## Product Purpose

回答一段研报里的数字能否在特定时点公开的财报中找到、怎么复算、哪里需要改。保留研究任务、可追溯报告、用户隔离、反馈与回放。

## Capabilities and Constraints

公开目录按披露日控制查询范围。登录后可上传一份年报核对原稿，或上传相邻年度的两份原件复算同比基数。核验依据为合并报表，注明期间、来源和单位。金融数字由 Java BigDecimal 计算。关键输入缺失时不出肯定结论。仅作研究辅助，不构成投资建议。研究报告遵循现有引用、合规与自动评测门禁。

## Operating Context

本地可演示，保留 Java 17、Spring Boot、MyBatis、MySQL 与 Vue 3。无外部 API Key 时明确披露数据来源与运行方式。
