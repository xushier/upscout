# Changelog

本项目遵循 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/) 规范，版本号遵循语义化版本。

## [v1.0.1] - 2026-12-02

### 修复
- 按 apcupsd NIS 二进制帧协议采集状态，修复真实 apcupsd 返回 `connection reset by peer` 的问题
- 修复弹窗入场时先出现在左上角再跳回中心的问题
- 更正 README 中 NIS 连通性测试说明与设计文档的协议描述

## [v1.0.0] - 2026-12-02

### 新增
- 多 UPS 并发采集，支持 apcupsd NIS（3551）只读监控
- 实时状态面板、历史曲线（1h/24h/7d/30d/1y）与事件中心
- 断电、来电、低电量、通信中断/恢复、序列号变更事件通知
- ntfy、Gotify、Webhook、企业微信应用、企业微信机器人、Telegram 六种渠道
- 渠道一键测试与冷却去重
- 主从关系推断、序列号交叉验证与手动确认
- Session 登录、API Token、登录限流与只读权限控制
- 明暗模式、六种主题色与移动端适配
- REST API 与 Prometheus `/metrics`
- Docker 多架构镜像与 GHCR 自动发布
