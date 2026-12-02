# UPScout（UPS 哨兵）设计与开发文档

| 项目 | 内容 |
|---|---|
| 软件名称 | UPScout（中文名：UPS 哨兵） |
| 仓库地址 | https://github.com/xushier/upscout |
| 镜像地址 | ghcr.io/xushier/upscout |
| 作者 | 小迪 |
| 文档版本 | v1.0 |
| 更新日期 | 2026-12-02 |
| 运行形态 | Docker 单容器，纯只读采集，无 agent、无 root、无宿主机依赖 |
| 开源协议 | MIT（建议） |

---

## 1. 项目概述

### 1.1 背景

家庭 / 小型机房环境使用 PVE + apcupsd 管理 APC UPS：一台 master 通过 USB 连接 UPS，另外若干 slave 通过 apcupsd 的 NIS 网络模式（`UPSTYPE net`）从 master 获取 UPS 状态。apcupsd 本身只有命令行（`apcaccess`、`apcupsd.events`），缺少可视化、历史记录和主动通知。

### 1.2 目标

构建一个自托管的 UPS 监控面板，满足：

1. 多主节点（多台带 UPS 的 master）统一监控；
2. 实时状态 + 历史曲线 + 事件中心；
3. 多通道异常通知（ntfy、gotify、webhook、企业微信应用、企业微信机器人、Telegram）；
4. 通知渠道可一键测试；
5. 提供 REST API 与 Prometheus 指标供其他程序调用；
6. 支持主从节点关系推断与展示；
7. 登录鉴权、明暗主题、六种主题色、移动端适配；
8. Docker 部署，多架构（amd64/arm64）镜像，GitHub 打 tag 自动发布。

### 1.3 非目标（明确不做）

| 不做的功能 | 原因 |
|---|---|
| 修改 apcupsd 配置、重启 apcupsd | 保持纯远程只读，避免在宿主机部署 agent 或暴露 root 权限 |
| 节点存活探测（ICMP/TCP/apcupsd 端口） | 需求方确认取消 |
| 读取 `apcupsd.events` 文件 | 需要宿主机文件访问权限，与纯远程架构冲突 |
| 多用户 / 权限体系 | 单管理员够用 |
| 国际化 | 中文界面为主 |

### 1.4 边界与前提

- 每台 master 的 apcupsd 已开启 `NETSERVER on`，容器的网络能访问其 `3551` 端口；
- NIS 协议为明文，仅建议在可信内网使用，跨网段请走 VPN 或反代隧道；
- 程序只消费 `3551` 的 UPS 状态，不依赖 PVE、不依赖 NAS 系统能力。

---

## 2. 功能需求清单

| 编号 | 功能 | 优先级 | 说明 |
|---|---|---|---|
| F01 | 多 UPS 采集 | P0 | 添加多个 master 的 `host:port`，并发采集 |
| F02 | 实时状态面板 | P0 | 状态、市电电压、负载、电池容量/电压、剩余时间、温度、型号、序列号 |
| F03 | 历史曲线 | P0 | 原始 10s 数据 + 5 分钟聚合，支持 1h/24h/7d/30d/1y 区间 |
| F04 | 事件中心 | P0 | 断电、恢复、低电量、通信中断/恢复、序列号变更、程序启动 |
| F05 | 主从关系推断 | P1 | 手动填 `master_host`，结合 `SERIALNO` 交叉验证，UI 显示推断/已确认 |
| F06 | 通知渠道 | P0 | ntfy、gotify、webhook、企业微信应用、企业微信机器人、Telegram |
| F07 | 测试通知 | P0 | 每个渠道单独测试，未保存配置也可测试 |
| F08 | 登录鉴权 | P0 | 单管理员账号，Session Cookie，API Token |
| F09 | 设置页 | P0 | 外观、采集参数、告警阈值、账号、Token、数据保留 |
| F10 | 明暗模式 + 六主题色 | P0 | 服务端保存 + 本地缓存 |
| F11 | 移动端适配 | P0 | 响应式布局、抽屉导航、底部 Tab |
| F12 | 关于页 | P0 | 版本号、CHANGELOG 时间线、GitHub、作者 |
| F13 | REST API | P0 | 供其他程序调用展示 |
| F14 | Prometheus 指标 | P1 | `/metrics` |
| F15 | Docker + 多架构 CI | P0 | latest + 版本号双标签，amd64/arm64 |

---

## 3. 总体架构

```
┌──────────────────────────── Docker 容器（单实例）────────────────────────────┐
│                                                                             │
│  ┌────────────┐   ┌────────────┐   ┌────────────┐   ┌────────────────────┐  │
│  │ Collector  │──►│   Store    │──►│  Notifier  │──►│  ntfy / gotify /   │  │
│  │ 每 10s 采集 │   │  SQLite    │   │ 状态机+去重 │   │  webhook / 企微 /  │  │
│  └─────┬──────┘   └─────┬──────┘   └────────────┘   │  Telegram          │  │
│        │                │                           └────────────────────┘  │
│        │          ┌─────▼──────┐                                            │
│        │          │  HTTP API  │◄──── Web UI（内嵌静态资源，React SPA）      │
│        │          │ /api/v1    │                                            │
│        │          │ /metrics   │                                            │
│        │          └────────────┘                                            │
│        │                                                                    │
└────────┼────────────────────────────────────────────────────────────────────┘
         │ TCP 3551（apcupsd NIS，只读）
         ▼
   master-1（UPS-A）   master-2（UPS-B）   ...
```

模块职责：

| 模块 | 职责 |
|---|---|
| `collector` | 连接各 UPS 的 3551，发送 `status`，解析文本，维护状态机，产生事件 |
| `store` | SQLite 读写、迁移、降采样、保留策略清理 |
| `notifier` | 渠道适配器、事件路由、级别过滤、冷却去重、测试发送 |
| `api` | REST 接口、认证中间件、Prometheus 指标、静态资源 |
| `web` | React SPA，构建产物通过 `go:embed` 打进二进制 |

数据流：采集 → 解析 → 写 `sample` → 状态迁移判断 → 写 `event` → 通知引擎 → 各渠道。

---

## 4. 技术选型

| 层 | 选型 | 理由 |
|---|---|---|
| 后端语言 | Go 1.24+ | 单二进制、交叉编译简单、内存占用低 |
| SQLite 驱动 | `modernc.org/sqlite` | 纯 Go 实现，`CGO_ENABLED=0`，多架构构建无障碍 |
| HTTP 框架 | 标准库 `net/http` + `chi` 路由 | 轻量，无需重型框架 |
| 日志 | `log/slog` | 标准库结构化日志 |
| 前端 | React + TypeScript + Vite | 生态成熟，构建快 |
| UI | Tailwind CSS + shadcn/ui | 符合既有审美，主题变量体系完善 |
| 图表 | Recharts | 降采样后数据量小，开发成本低 |
| 数据请求 | TanStack Query | 轮询、缓存、错误重试 |
| 构建 | Docker Buildx + GitHub Actions | 多架构、双标签 |
| 运行镜像 | `gcr.io/distroless/static-debian12:nonroot` | 体积小、自带 CA、非 root |

---

## 5. 数据模型（SQLite）

### 5.1 表结构

```sql
-- UPS / 采集端点
CREATE TABLE ups (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    name         TEXT    NOT NULL,              -- 显示名，如 "pve 机房 UPS"
    host         TEXT    NOT NULL,              -- IP 或域名
    port         INTEGER NOT NULL DEFAULT 3551,
    role         TEXT    NOT NULL DEFAULT 'master', -- master | slave
    master_host  TEXT,                          -- role=slave 时手填，用于推断
    parent_id    INTEGER,                       -- 推断/确认的父 UPS id
    link_state   TEXT,                          -- inferred | inferred_serial | conflict | unmatched | confirmed | NULL
    enabled      INTEGER NOT NULL DEFAULT 1,
    created_at   INTEGER NOT NULL,
    updated_at   INTEGER NOT NULL,
    UNIQUE(host, port)
);

-- 原始采样（默认 10s）
CREATE TABLE sample (
    ups_id    INTEGER NOT NULL,
    ts        INTEGER NOT NULL,                 -- Unix 秒
    status    TEXT    NOT NULL,                 -- ONLINE | ONBATT | LOWBATT | UNKNOWN
    linev     REAL,      -- 输入电压 V
    loadpct   REAL,      -- 负载 %
    bcharge   REAL,      -- 电池容量 %
    timeleft  REAL,      -- 剩余时间 分钟
    battv     REAL,      -- 电池电压 V
    itemp     REAL,      -- 温度 ℃
    numxfers  INTEGER,
    tonbatt   INTEGER,
    PRIMARY KEY (ups_id, ts)
) WITHOUT ROWID;
CREATE INDEX idx_sample_ts ON sample(ts);

-- 5 分钟聚合
CREATE TABLE sample_agg (
    ups_id    INTEGER NOT NULL,
    bucket    INTEGER NOT NULL,                 -- 5 分钟对齐的 Unix 秒
    linev_avg REAL, loadpct_avg REAL, bcharge_avg REAL, timeleft_avg REAL,
    battv_avg REAL, itemp_avg REAL,
    status    TEXT,                             -- 桶内最严重状态
    PRIMARY KEY (ups_id, bucket)
) WITHOUT ROWID;

-- 事件
CREATE TABLE event (
    id        INTEGER PRIMARY KEY AUTOINCREMENT,
    ups_id    INTEGER,
    type      TEXT    NOT NULL,                 -- 见 7.1
    level     TEXT    NOT NULL,                 -- info | warning | critical
    message   TEXT    NOT NULL,
    detail    TEXT,                             -- JSON 附加字段
    created_at INTEGER NOT NULL,
    notified  INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX idx_event_time ON event(created_at DESC);

-- 通知渠道
CREATE TABLE channel (
    id        INTEGER PRIMARY KEY AUTOINCREMENT,
    name      TEXT    NOT NULL,
    type      TEXT    NOT NULL,                 -- ntfy | gotify | webhook | wecom_app | wecom_bot | telegram
    config    TEXT    NOT NULL,                 -- JSON，见 7.3
    enabled   INTEGER NOT NULL DEFAULT 1,
    min_level TEXT    NOT NULL DEFAULT 'info',  -- info | warning | critical
    cooldown  INTEGER NOT NULL DEFAULT 300,     -- 秒
    created_at INTEGER NOT NULL
);

-- 全局设置（key-value）
CREATE TABLE setting (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);
-- 预置：appearance.theme, appearance.mode, collect.interval, collect.timeout,
--       collect.fail_threshold, alert.battery_low, alert.runtime_low,
--       retain.sample_days, retain.agg_days, session.secret

-- API Token（外部程序调用）
CREATE TABLE api_token (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    name        TEXT NOT NULL,
    token_hash  TEXT NOT NULL,
    created_at  INTEGER NOT NULL,
    last_used_at INTEGER
);

-- 登录会话
CREATE TABLE session (
    id         TEXT PRIMARY KEY,                -- 随机 32 字节 hex
    token_hash TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    expires_at INTEGER NOT NULL
);

-- 管理员账号（单行）
CREATE TABLE admin_user (
    id            INTEGER PRIMARY KEY CHECK (id = 1),
    username      TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    updated_at    INTEGER NOT NULL
);
```

### 5.2 保留策略

| 数据 | 默认保留 | 清理方式 |
|---|---|---|
| `sample` 原始 10s | 7 天 | 每小时删除过期行 |
| `sample_agg` 5 分钟 | 365 天 | 每小时删除过期行 |
| `event` | 最近 1000 条 / 180 天 | 每小时清理 |
| `session` | 过期即删 | 每小时清理 |

降采样任务每小时执行：把上一小时内的 `sample` 按 5 分钟桶聚合并 upsert 到 `sample_agg`（幂等）。

### 5.3 迁移

启动时读取 `PRAGMA user_version`，按版本号顺序执行内嵌迁移脚本，事务内完成。

---

## 6. 采集与状态机

### 6.1 NIS 采集

- 建立 TCP 连接，按 NIS 帧协议发送 `status`：2 字节大端长度 + 命令内容；
- 逐帧读取响应（2 字节大端长度 + 消息内容），长度为 `0` 表示结束；帧内容按第一个 `:` 拆分为 `KEY / VALUE`，key 去空格、value 去空白；
- 超时默认 3 秒；解析失败视为一次采集失败。

### 6.2 解析字段

| 字段 | 用途 |
|---|---|
| `STATUS` | 主状态：包含 `ONBATT` / `LOWBATT` / `ONLINE` 字符串判断 |
| `LINEV` | 输入电压 |
| `LOADPCT` | 负载百分比 |
| `BCHARGE` | 电池容量百分比 |
| `TIMELEFT` | 剩余时间（分钟） |
| `BATTV` | 电池电压 |
| `ITEMP` | 温度 |
| `NUMXFERS` / `TONBATT` | 转移次数 / 电池供电秒数（部分机型不提供，允许为空） |
| `MODEL` / `SERIALNO` / `FIRMWARE` | 设备信息，用于主从交叉验证与展示 |
| `HOSTNAME` | apcupsd 所在机器名，用于展示 |

数值解析规则：取字符串开头的数值部分（支持小数、负号），忽略单位后缀；空值或 `N/A` 记为 NULL。

### 6.3 状态机

状态集合：`ONLINE`、`ONBATT`、`LOWBATT`、`UNKNOWN`。

```
            断电                    低电量
  ONLINE ──────────► ONBATT ──────────────► LOWBATT
     ▲                 │                      │
     │   来电/恢复       │        来电/恢复     │
     └─────────────────┴──────────────────────┘
```

判定规则：

- `STATUS` 含 `LOWBATT`，或（`BCHARGE` ≤ 低电量阈值）或（`TIMELEFT` ≤ 剩余时间阈值）→ `LOWBATT`；
- `STATUS` 含 `ONBATT` → `ONBATT`；
- `STATUS` 含 `ONLINE` 且不满足以上 → `ONLINE`；
- 其余 → `UNKNOWN`。

默认阈值：`BCHARGE ≤ 20%` 或 `TIMELEFT ≤ 5 分钟`（设置页可改）。

事件只在**状态迁移**时产生，同一状态持续不重复产生。

### 6.4 通信失败判定

- 单次失败不立即告警；
- 连续 `fail_threshold` 次（默认 3）失败 → 状态置 `COMM_LOST`，产生 `ups.comm.lost` 事件；
- 恢复后连续 2 次成功 → 产生 `ups.comm.back` 事件并恢复正常采集；
- 通信中断期间曲线断点（不写 NULL 采样，前端按时间间隔断线展示）。

### 6.5 主从关系推断

字段：`role`（master/slave）、`master_host`（slave 手填）、`parent_id`、`link_state`。

推断流程（UPS 配置变更或每次采集成功后触发）：

1. `role = slave` 且 `master_host` 非空；
2. 在 `ups` 表中查找 `host` 等于 `master_host`、`role = master` 的条目（IP 与主机名均支持，忽略端口）；
3. 找不到 → `link_state = unmatched`，`parent_id = NULL`；
4. 找到 → `parent_id` 设为该条目，`link_state = inferred`；
5. 对比两者 `SERIALNO`：
   - 相同 → `link_state = inferred_serial`（高置信，UI 显示"序列号一致"）；
   - 不同 → `link_state = conflict`（UI 提示"master_ip 与数据源不一致，请检查"）；
6. 用户点击"确认关联" → `link_state = confirmed`，此后不再自动覆盖；
7. 用户点击"解除关联" → 清空 `parent_id` 与 `link_state`。

UI 徽标：`推断`（灰）、`序列号一致`（蓝）、`已确认`（绿）、`关联存疑`（黄）、`未匹配`（红）。

另有一条纯自动提示：两个条目 `HOSTNAME` 不同但 `SERIALNO` 相同 → 提示"疑似主从关系，请确认"。

---

## 7. 事件与通知

### 7.1 事件类型

| type | level | 触发条件 |
|---|---|---|
| `ups.power.out` | critical | ONLINE → ONBATT |
| `ups.power.back` | info | ONBATT/LOWBATT → ONLINE |
| `ups.lowbattery` | critical | ONBATT → LOWBATT |
| `ups.battery.recovered` | info | LOWBATT → ONBATT |
| `ups.comm.lost` | critical | 连续采集失败达到阈值 |
| `ups.comm.back` | info | 通信恢复 |
| `ups.serial.changed` | warning | 同一 ups_id 的 `SERIALNO` 与上次不同 |
| `system.started` | info | 程序启动（可选通知） |

### 7.2 去重与冷却

- 状态迁移本身保证同一状态不重复触发；
- 每个渠道记录"同一 `ups_id + type` 最近发送时间"，冷却期（默认 300 秒）内不重复发送；
- 冷却时间可按渠道配置；`critical` 事件不受冷却限制（避免漏掉关机前最后告警），但同类事件状态机已保证只发一次。

### 7.3 渠道适配

| 渠道 | type | config 字段 | 请求方式 |
|---|---|---|---|
| ntfy | `ntfy` | `server`、`topic`、`token?`、`priority?` | `POST {server}/{topic}`，Header `Authorization: Bearer {token}`，body 纯文本，`Title`/`Priority` 走 Header |
| gotify | `gotify` | `server`、`token`、`priority?` | `POST {server}/message?token={token}`，JSON `{title, message, priority}` |
| 通用 webhook | `webhook` | `url`、`method`（默认 POST）、`headers{}`、`body_template?` | 默认发送固定 JSON（见下），支持 `{{title}}` `{{message}}` `{{level}}` 等占位符 |
| 企业微信应用 | `wecom_app` | `corpid`、`corpsecret`、`agentid`、`touser`（默认 `@all`） | 先 `GET /cgi-bin/gettoken` 取 token（缓存 7200s），再 `POST /cgi-bin/message/send` |
| 企业微信机器人 | `wecom_bot` | `webhook_url` | `POST {webhook_url}`，`msgtype: markdown` |
| Telegram | `telegram` | `bot_token`、`chat_id`、`proxy?` | `POST https://api.telegram.org/bot{token}/sendMessage`（支持 `HTTPS_PROXY`） |

通用 webhook 默认 JSON：

```json
{
  "title": "[严重] UPS 断电",
  "message": "节点: pve (10.10.10.226)\n状态: ONBATT\n电池: 100%\n剩余: 25 分钟",
  "level": "critical",
  "event": "ups.power.out",
  "ups": { "name": "pve", "host": "10.10.10.226", "status": "ONBATT" },
  "timestamp": "2026-12-02T15:00:00+08:00"
}
```

### 7.4 测试通知

API：`POST /api/v1/channels/test`

- 请求体支持两种：
  - `{ "id": 3 }`：测试已保存渠道；
  - `{ "type": "ntfy", "config": { ... } }`：测试未保存配置（"保存并测试"场景）。
- 发送固定消息：`[UPScout] 测试通知 · 渠道: {name} · 2026-12-02 15:00:00`
- 返回：

```json
{ "ok": true, "status": 200, "latency_ms": 132, "response": "ok" }
```

失败时返回 `ok: false` 与 `error`（HTTP 码、超时、DNS、鉴权失败等原文），前端用 toast 展示。
测试通知不写 `event` 表、不触发冷却。

---

## 8. API 设计

### 8.1 认证

| 方式 | 场景 | 说明 |
|---|---|---|
| Session Cookie | Web UI | `POST /api/v1/auth/login` 后下发 `upscout_session`，`HttpOnly`、`SameSite=Lax`、`Path=/`，默认 7 天，滑动续期 |
| API Token | 外部程序 | `Authorization: Bearer <token>`，设置页创建，仅只读权限 |

登录失败限制：同 IP 每分钟 5 次，超限锁定 5 分钟（内存计数）。

### 8.2 端点

| 方法 | 路径 | 说明 | 鉴权 |
|---|---|---|---|
| POST | `/api/v1/auth/login` | 登录 | 否 |
| POST | `/api/v1/auth/logout` | 登出 | 是 |
| GET | `/api/v1/auth/me` | 当前用户 | 是 |
| GET | `/api/v1/ups` | UPS 列表 + 当前状态 + 主从信息 | 是 |
| POST | `/api/v1/ups` | 新增 UPS | 是 |
| PUT | `/api/v1/ups/{id}` | 修改 UPS | 是 |
| DELETE | `/api/v1/ups/{id}` | 删除 UPS | 是 |
| POST | `/api/v1/ups/{id}/link` | 确认 / 解除主从关联 | 是 |
| GET | `/api/v1/ups/{id}/samples?from=&to=&step=` | 历史数据（`step` 支持 `raw/5m`） | 是 |
| GET | `/api/v1/events?limit=&before=&level=&ups_id=` | 事件流 | 是 |
| GET | `/api/v1/channels` | 渠道列表 | 是 |
| POST | `/api/v1/channels` | 新增渠道 | 是 |
| PUT | `/api/v1/channels/{id}` | 修改渠道 | 是 |
| DELETE | `/api/v1/channels/{id}` | 删除渠道 | 是 |
| POST | `/api/v1/channels/test` | 测试通知 | 是 |
| GET | `/api/v1/settings` | 全局设置 | 是 |
| PUT | `/api/v1/settings` | 更新全局设置 | 是 |
| GET | `/api/v1/tokens` | API Token 列表 | 是 |
| POST | `/api/v1/tokens` | 创建 Token（仅返回一次明文） | 是 |
| DELETE | `/api/v1/tokens/{id}` | 删除 Token | 是 |
| GET | `/api/v1/meta` | 版本、commit、构建时间、作者、仓库、CHANGELOG | 否 |
| GET | `/healthz` | 健康检查 | 否 |
| GET | `/metrics` | Prometheus 指标 | Token 可选 |

### 8.3 示例：UPS 列表

```json
{
  "items": [
    {
      "id": 1,
      "name": "pve",
      "host": "10.10.10.226",
      "port": 3551,
      "role": "master",
      "status": "ONLINE",
      "online": true,
      "hostname": "pve",
      "model": "Back-UPS 850",
      "serialno": "AS1234567890",
      "linev": 231.0,
      "loadpct": 18.0,
      "bcharge": 100.0,
      "timeleft": 28.0,
      "battv": 13.6,
      "itemp": 28.0,
      "comm_failures": 0,
      "updated_at": 1764660000,
      "parent_id": null,
      "link_state": null,
      "children": []
    }
  ]
}
```

### 8.4 Prometheus 指标

```
upscout_ups_online{name,host}                0/1
upscout_ups_on_battery{name,host}            0/1
upscout_ups_low_battery{name,host}           0/1
upscout_line_voltage_volts{name,host}
upscout_load_percent{name,host}
upscout_battery_charge_percent{name,host}
upscout_battery_runtime_minutes{name,host}
upscout_battery_voltage_volts{name,host}
upscout_temperature_celsius{name,host}
upscout_collect_success_total{name,host}
upscout_collect_failure_total{name,host}
upscout_events_total{type,level}
```

### 8.5 错误格式

```json
{ "error": { "code": "invalid_config", "message": "ntfy server 地址不合法" } }
```

HTTP 状态码：400 参数错误、401 未登录、403 无权限、404 不存在、409 冲突（重复 host:port）、429 限流、500 内部错误。

### 8.6 版本接口

`GET /api/v1/meta`：

```json
{
  "name": "UPScout",
  "version": "v1.0.0",
  "commit": "3f2a1c9",
  "build_date": "2026-12-02T10:00:00Z",
  "author": "小迪",
  "repository": "https://github.com/xushier/upscout",
  "changelog": [
    {
      "version": "v1.0.0",
      "date": "2026-12-02",
      "sections": [
        { "type": "新增", "items": ["多 UPS 实时监控", "六种通知渠道"] }
      ]
    }
  ]
}
```

CHANGELOG 在构建时通过 `go:embed` 打进二进制，解析 Keep a Changelog 格式，不依赖外网。

---

## 9. 前端设计

### 9.1 页面结构

| 路由 | 页面 | 内容 |
|---|---|---|
| `/login` | 登录 | 居中卡片，用户名/密码，记住我 |
| `/` | 总览 | UPS 卡片网格：状态徽标、电压/负载/电池/剩余时间、迷你曲线、主从标识 |
| `/ups/:id` | UPS 详情 | 实时大卡、历史曲线（区间切换）、设备信息、事件列表、主从关系 |
| `/events` | 事件中心 | 时间线，按级别/节点筛选，分页 |
| `/channels` | 通知渠道 | 渠道卡片列表，新增/编辑抽屉，测试按钮 |
| `/settings` | 设置 | 外观、采集、告警阈值、账号、API Token、数据保留 |
| `/about` | 关于 | 版本、CHANGELOG 时间线、GitHub、作者 |

桌面端左侧导航栏（宽 220px）；`< lg` 断点折叠为顶部栏 + Sheet 抽屉；`< sm` 增加底部 Tab（总览 / 事件 / 设置）。

### 9.2 移动端适配

- 使用 Tailwind 响应式断点：`sm 640`、`lg 1024`；
- 总览卡片：`grid-cols-1 sm:grid-cols-2 xl:grid-cols-3`；
- 图表面板高度：手机 200px、桌面 320px，宽度 100%；
- 表格类内容在移动端改为卡片列表，避免横向滚动；
- 可点击元素最小 44×44px，抽屉全屏宽度 85%；
- 页面容器加 `env(safe-area-inset-*)` 内边距；
- 图表 `ResponsiveContainer` 自适应，触摸显示 tooltip。

### 9.3 主题系统

- 模式：`light` / `dark` / `system`，`<html class="dark">` 切换；
- 六种主题色：海蓝 `blue`、青碧 `cyan`、森绿 `emerald`、星紫 `violet`、暖橙 `orange`、玫红 `rose`；
- 实现：每组主题色定义一组 CSS 变量（`--primary`、`--primary-foreground`、`--ring`、`--chart-1..5`），shadcn/ui 组件自动继承；
- 外观设置保存到服务端 `setting` 表（`appearance.mode`、`appearance.theme`），同时写 `localStorage` 用于首屏无闪烁；
- 登录页跟随系统模式，不写入用户设置。

示例变量：

```css
:root[data-theme="blue"] {
  --primary: oklch(0.55 0.18 250);
  --primary-foreground: oklch(0.98 0 0);
  --ring: oklch(0.55 0.18 250);
}
:root.dark[data-theme="blue"] {
  --primary: oklch(0.65 0.16 250);
  --primary-foreground: oklch(0.15 0 0);
}
```

### 9.4 关于页

- 顶部：Logo、软件名、版本号、commit 短哈希、构建日期；
- 作者：小迪；
- 仓库：`https://github.com/xushier/upscout`（新窗口打开）；
- 更新日志：时间线组件，按版本倒序，每个版本展示日期与分类条目；
- 版本数据来自 `GET /api/v1/meta`，离线可用。

### 9.5 刷新策略

- 总览：轮询 `/api/v1/ups`，5 秒一次；
- 详情曲线：10 秒一次增量刷新；
- 事件：15 秒；
- 页面隐藏（`document.hidden`）时暂停轮询，恢复可见时立即刷新。

---

## 10. 部署

### 10.1 Dockerfile（多阶段）

```dockerfile
# --- 前端构建 ---
FROM node:22-alpine AS web-builder
WORKDIR /web
COPY web/package*.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# --- 后端构建 ---
FROM golang:1.24-alpine AS go-builder
ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_DATE=unknown
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web-builder /web/dist ./internal/web/dist
RUN CGO_ENABLED=0 go build -trimpath \
    -ldflags "-s -w -X main.version=${VERSION} -X main.commit=${COMMIT} -X main.buildDate=${BUILD_DATE}" \
    -o /out/upscout ./cmd/upscout

# --- 运行 ---
FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=go-builder /out/upscout /usr/local/bin/upscout
EXPOSE 8080
VOLUME ["/data"]
ENTRYPOINT ["/usr/local/bin/upscout"]
```

### 10.2 docker-compose.yml

```yaml
services:
  upscout:
    image: ghcr.io/xushier/upscout:latest
    container_name: upscout
    restart: unless-stopped
    ports:
      - "8090:8080"
    volumes:
      - ./data:/data
    environment:
      TZ: Asia/Shanghai
      ADMIN_USERNAME: admin
      ADMIN_PASSWORD: change-me-on-first-login
      # DATA_DIR: /data
      # LOG_LEVEL: info
```

首次启动用 `ADMIN_USERNAME` / `ADMIN_PASSWORD` 初始化管理员；若未提供密码，随机生成并打印到容器日志（`docker logs upscout` 查看）。登录后请在设置页修改密码。

### 10.3 环境变量

| 变量 | 默认 | 说明 |
|---|---|---|
| `PORT` | `8080` | 监听端口 |
| `DATA_DIR` | `/data` | SQLite 与数据目录 |
| `TZ` | `Asia/Shanghai` | 时区，影响展示与通知时间 |
| `ADMIN_USERNAME` | `admin` | 初始管理员用户名（仅首次启动生效） |
| `ADMIN_PASSWORD` | 随机生成 | 初始密码（仅首次启动生效） |
| `LOG_LEVEL` | `info` | `debug/info/warn/error` |
| `TRUST_PROXY` | `true` | 是否信任反代头（用于取真实 IP 做限流） |

### 10.4 反向代理

用现有 Lucky 反代到 `http://NAS_IP:8090`，启用 HTTPS。`TRUST_PROXY=true` 时读取 `X-Forwarded-For` 做登录限流。

容器只需要访问各 master 的 `3551`；建议在 PVE 防火墙仅放行 NAS 的 IP 访问 3551。

---

## 11. 构建与发布

### 11.1 版本号规范

- 语义化版本：`vMAJOR.MINOR.PATCH`，Git tag 即版本号；
- tag 推送触发 CI，镜像标签为 `latest` + `vX.Y.Z`（metadata 自动去掉 `v` 前缀生成 `X.Y.Z`）。

### 11.2 本地构建脚本

`scripts/build.sh`：

```bash
#!/usr/bin/env bash
set -euo pipefail
VERSION="${1:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}"
COMMIT="$(git rev-parse --short HEAD 2>/dev/null || echo unknown)"
BUILD_DATE="$(date -u +%Y-%m-%dT%H:%M:%SZ)"

docker buildx build \
  --platform linux/amd64,linux/arm64 \
  --build-arg VERSION="${VERSION}" \
  --build-arg COMMIT="${COMMIT}" \
  --build-arg BUILD_DATE="${BUILD_DATE}" \
  -t "upscout:${VERSION}" \
  -t "upscout:latest" \
  --push=false \
  "$@" .
```

> 多架构构建产物无法直接 `--load` 到本地，本地调试请用 `--platform linux/amd64 --load`；发布交给 CI。

`scripts/dev.sh`：本地开发启动（`go run` + `vite dev`，前端代理到后端 8080）。

### 11.3 GitHub Actions

`.github/workflows/release.yml`：

```yaml
name: release

on:
  push:
    tags:
      - "v*.*.*"

permissions:
  contents: read
  packages: write

jobs:
  docker:
    runs-on: ubuntu-latest
    steps:
      - name: Checkout
        uses: actions/checkout@v4

      - name: Set up QEMU
        uses: docker/setup-qemu-action@v3

      - name: Set up Buildx
        uses: docker/setup-buildx-action@v3

      - name: Login GHCR
        uses: docker/login-action@v3
        with:
          registry: ghcr.io
          username: ${{ github.actor }}
          password: ${{ secrets.GITHUB_TOKEN }}

      - name: Docker metadata
        id: meta
        uses: docker/metadata-action@v5
        with:
          images: ghcr.io/xushier/upscout
          tags: |
            type=semver,pattern={{version}}
            type=raw,value=latest

      - name: Build and push
        uses: docker/build-push-action@v6
        with:
          context: .
          platforms: linux/amd64,linux/arm64
          push: true
          tags: ${{ steps.meta.outputs.tags }}
          labels: ${{ steps.meta.outputs.labels }}
          build-args: |
            VERSION=${{ github.ref_name }}
            COMMIT=${{ github.sha }}
            BUILD_DATE=${{ github.event.head_commit.timestamp }}
          cache-from: type=gha
          cache-to: type=gha,mode=max
```

说明：

- 权限 `packages: write` 使用内置 `GITHUB_TOKEN` 推 GHCR，无需额外 secret；
- 可选同步 Docker Hub：增加 `docker/login-action` 登录 `docker.io`，metadata 增加 `ghcr.io/xushier/upscout,docker.io/xushier/upscout` 双镜像；
- 版本号、commit、构建时间通过 `build-arg` 注入 `-ldflags`，`/api/v1/meta` 与关于页展示。

### 11.4 CHANGELOG 规范

根目录 `CHANGELOG.md` 使用 Keep a Changelog 格式：

```markdown
# Changelog

## [v1.0.0] - 2026-12-02

### 新增
- 多 UPS 实时监控与历史曲线
- 六种通知渠道与测试通知

### 修复
- 无
```

构建时 `go:embed` 进二进制，`/api/v1/meta` 返回解析后的结构化数据。

---

## 12. 安全设计

| 项 | 措施 |
|---|---|
| 密码存储 | bcrypt（cost 12） |
| 会话 | 随机 32 字节 token，DB 存 SHA-256 哈希，Cookie `HttpOnly` + `SameSite=Lax`，7 天过期 |
| 登录限流 | 同 IP 5 次/分钟，锁定 5 分钟 |
| API Token | 只读，DB 存哈希，可随时撤销，记录最后使用时间 |
| 容器 | distroless + 非 root（`nonroot:nonroot`） |
| 数据目录 | `/data` 卷，仅容器用户可写 |
| NIS 明文 | 文档明确提示仅内网使用，建议防火墙限制来源 |
| 渠道密钥 | 存 DB，API 返回时脱敏（`token` 仅显示后 4 位） |
| 响应头 | `X-Content-Type-Options: nosniff`、`X-Frame-Options: DENY`、`Referrer-Policy` |
| CSRF | 同源 Cookie + `SameSite=Lax`，写接口校验 `Origin` |

---

## 13. 目录结构

```
upscout/
├── cmd/
│   └── upscout/
│       └── main.go              # 入口、版本变量、embed 前端
├── internal/
│   ├── api/                     # 路由、handler、中间件、metrics
│   ├── auth/                    # 登录、会话、Token
│   ├── collector/               # NIS 采集、解析、状态机、主从推断
│   ├── notifier/                # 渠道适配器、路由、冷却
│   ├── store/                   # SQLite、迁移、降采样
│   ├── config/                  # 环境变量、默认设置
│   ├── version/                 # CHANGELOG 解析、版本信息
│   └── web/                     # //go:embed dist（构建时生成）
├── web/
│   ├── src/
│   │   ├── pages/               # Login/Overview/Detail/Events/Channels/Settings/About
│   │   ├── components/          # shadcn 组件 + 业务组件
│   │   ├── lib/                 # api client、query、主题
│   │   └── main.tsx
│   ├── index.html
│   ├── package.json
│   └── vite.config.ts
├── scripts/
│   ├── build.sh
│   └── dev.sh
├── .github/workflows/release.yml
├── CHANGELOG.md
├── Dockerfile
├── docker-compose.yml
├── go.mod
└── README.md
```

---

## 14. 开发里程碑

| 阶段 | 交付内容 | 验收方式 |
|---|---|---|
| M1 | Go 骨架、SQLite 迁移、NIS 采集与解析、状态机 | 用 mock NIS 服务与真实 apcupsd 验证采集 |
| M2 | REST API、登录、Session、API Token、设置存储 | curl 覆盖全部端点 |
| M3 | 前端框架、登录页、总览、UPS 详情与曲线 | 浏览器联调，含移动端视口 |
| M4 | 事件中心、通知渠道、测试通知、冷却去重 | 模拟状态迁移验证各渠道收到消息 |
| M5 | 设置页、主题系统、关于页、移动端打磨 | 明暗 × 六主题截图检查 |
| M6 | Dockerfile、compose、构建脚本、CI、README | 本地构建 + tag 触发 GHCR 双标签多架构 |

---

## 15. 验收清单

- [ ] 添加 2 个 master，总览同时显示，5 秒刷新
- [ ] 断开某个 master 的 3551，连续 3 次后产生通信中断事件并推送，恢复后推送恢复
- [ ] 模拟 ONBATT → LOWBATT → ONLINE，事件顺序正确且每类只推送一次
- [ ] 添加 slave 并填写 master_host，显示"推断"；序列号一致时显示"序列号一致"；手动确认后显示"已确认"
- [ ] 六种渠道均可通过"测试"按钮发出消息，失败时展示具体错误
- [ ] 历史曲线可切换 1h/24h/7d/30d/1y，跨区间数据连续
- [ ] 明暗模式 + 六主题色切换无闪烁，刷新后保持
- [ ] 手机宽度 375px 下无横向滚动，底部 Tab 可用
- [ ] 关于页显示版本、CHANGELOG 时间线、GitHub 链接、作者"小迪"
- [ ] `/metrics` 可被 Prometheus 抓取，指标齐全
- [ ] API Token 可调用只读接口，撤销后立即失效
- [ ] tag 推送后 GHCR 出现 `latest` 与 `vX.Y.Z` 双标签，`docker manifest inspect` 包含 amd64/arm64

---

## 附录 A：apcaccess 关键字段参考

| 字段 | 含义 | 示例 |
|---|---|---|
| `APC` | 协议标识 | `001,036,0843` |
| `DATE` | 采样时间 | `2026-12-02 14:49:15 +0800` |
| `HOSTNAME` | apcupsd 所在主机 | `pve` |
| `VERSION` | apcupsd 版本 | `3.14.14` |
| `UPSNAME` | UPS 名称 | `pve` |
| `MODEL` | 型号 | `Back-UPS 850` |
| `STATUS` | 状态 | `ONLINE` / `ONBATT` / `LOWBATT` |
| `LINEV` | 输入电压 | `231.0 Volts` |
| `LOADPCT` | 负载 | `18.0 Percent` |
| `BCHARGE` | 电池容量 | `100.0 Percent` |
| `TIMELEFT` | 剩余时间 | `28.0 Minutes` |
| `BATTV` | 电池电压 | `13.6 Volts` |
| `ITEMP` | 温度 | `28.0 C` |
| `NUMXFERS` | 转电池次数（部分机型恒 0） | `0` |
| `TONBATT` | 本次电池供电秒数 | `0 Seconds` |
| `SERIALNO` | 序列号 | `AS1234567890` |

## 附录 B：通知消息模板

```
[严重] UPS 断电
节点: pve (10.10.10.226)
状态: ONBATT
电池: 100% | 负载: 18% | 剩余: 25 分钟
时间: 2026-12-02 15:00:00
```

```
[警告] UPS 通信中断
节点: pve (10.10.10.226)
连续 3 次采集失败，最后一次成功于 2026-12-02 14:59:50
```

```
[信息] UPS 供电恢复
节点: pve (10.10.10.226)
状态: ONLINE | 电池: 98%
断电时长: 2 分 10 秒
```
