# UPScout（UPS 哨兵）

自托管的 UPS 监控面板：通过 apcupsd NIS 协议（TCP 3551）或 NUT upsd 协议（TCP 3493）只读采集多台 UPS 状态，提供实时面板、历史曲线、事件中心与多通道通知。无 agent、无 root、无宿主机依赖，单容器即可运行。

- **多节点采集**：同时监控多台 master / slave，按 10 秒间隔并发采集
- **实时面板**：状态、输入电压、负载、电池容量、剩余时间、电池电压、温度、型号与序列号
- **总览检索**：按名称、地址、型号或序列号搜索，支持状态筛选与多种排序
- **历史曲线**：1 小时 / 24 小时 / 7 天 / 30 天 / 1 年，自动降采样
- **历史数据导出**：在 UPS 详情页按当前时间范围导出采样 CSV，包含状态、输入电压、负载、电池、温度与供电时长
- **事件中心**：断电、恢复、低电量、通信中断/恢复、序列号变更、自定义规则触发/恢复、电池更换提醒
- **事件导出**：按级别与 UPS 筛选后导出 CSV，便于审计与事故复盘
- **自定义告警规则**：按负载、温度、输入电压、剩余续航、电池电量设置高于/低于阈值，支持持续时长与 warning / critical 级别，可仅对单台或对所有 UPS 生效
- **电池健康提醒**：自动解析电池安装日期，按月龄阈值（默认 36 个月）提醒更换
- **告警静默**：按维护窗口临时静默单台 UPS 的通知，事件照常记录
- **每日巡检摘要**：每天定时汇总节点状态、近 24 小时事件与断电情况，推送到所有已启用渠道
- **主从推断**：根据 `master_host` 与 `SERIALNO` 自动推断并支持手动确认
- **通知渠道**：ntfy、Gotify、Webhook、企业微信应用、企业微信机器人、Telegram、钉钉、飞书、Bark、PushPlus、Server酱、SMTP 邮件，支持单渠道测试与冷却去重
- **认证与 API**：Session 登录 + 只读 API Token；提供 REST API 与 Prometheus `/metrics`
- **界面**：中文、明暗模式、六种主题色、移动端适配

## 快速开始

### Docker Compose

```yaml
services:
  upscout:
    image: ghcr.io/xushier/upscout:latest
    container_name: upscout
    restart: unless-stopped
    ports:
      - "8080:8080"
    environment:
      TZ: Asia/Shanghai
      ADMIN_USERNAME: admin
      # ADMIN_PASSWORD: change-me
    volumes:
      - ./data:/data
```

> **重要**：运行镜像基于 distroless，以非 root 用户（uid/gid `65532`）运行。使用 bind mount 时，需要先给数据目录授权，否则无法写入 SQLite：
>
> ```bash
> mkdir -p ./data
> sudo chown -R 65532:65532 ./data
> ```
>
> 也可以改用命名卷 `upscout-data:/data`，由 Docker 自动处理权限。

启动：

```bash
docker compose up -d
docker logs upscout
```

若未设置 `ADMIN_PASSWORD`，首次启动会自动生成随机管理员密码并打印在容器日志中。登录后可在「设置 → 账号安全」中修改用户名与密码。

### docker run

```bash
mkdir -p ./data
sudo chown -R 65532:65532 ./data

docker run -d \
  --name upscout \
  --restart unless-stopped \
  -p 8080:8080 \
  -v "$(pwd)/data:/data" \
  -e TZ=Asia/Shanghai \
  -e ADMIN_USERNAME=admin \
  -e ADMIN_PASSWORD=change-me \
  ghcr.io/xushier/upscout:latest
```

### 反向代理

建议在容器前使用 Nginx / Caddy / Traefik 提供 HTTPS。若代理可信，保持 `TRUST_PROXY=true` 以获取真实客户端 IP；直接暴露时请改为 `false`。

## 配置

| 环境变量 | 默认值 | 说明 |
|---|---|---|
| `PORT` | `8080` | HTTP 监听端口 |
| `DATA_DIR` | `/data` | SQLite 数据目录 |
| `ADMIN_USERNAME` | `admin` | 首次启动创建的管理员用户名 |
| `ADMIN_PASSWORD` | 随机生成 | 首次启动设置的管理员密码；已初始化后不会覆盖 |
| `LOG_LEVEL` | `info` | `debug` / `info` / `warn` / `error` |
| `TRUST_PROXY` | `true` | 是否信任 `X-Forwarded-For` / `X-Real-IP` |
| `TZ` | `Asia/Shanghai` | 时区 |

## 使用说明

### 添加 UPS

每台被监控机器需要安装并运行 apcupsd，且开启 NIS 服务：

```conf
# /etc/apcupsd/apcupsd.conf
NETSERVER on
NISIP 0.0.0.0
```

在「总览 → 添加 UPS」中填写 apcupsd 所在机器的 IP / 域名与端口（默认 `3551`）。程序只会发送 `status` 命令并读取状态，不会修改任何配置。

如果设备由 NUT（Network UPS Tools）管理，在添加 UPS 时把服务类型切换为「NUT upsd」，填写 upsd 地址、端口（默认 `3493`）以及 `upsc -l` 列出的 UPS 名称（默认 `ups`）。同一 NUT 服务器可以添加多台 UPS；upsd 需要允许该主机执行只读的 `LIST` 命令（默认允许，若配置了 ACL 需放行）。

#### 连接失败排查

- `connect: connection refused`：远端未监听 3551，确认已设置 `NETSERVER on` 并重启 apcupsd。
- `read: connection reset by peer`：端口可连接，但被远端主动断开。请确认 `NISIP 0.0.0.0`、apcupsd 已重启，并检查防火墙、TCP Wrappers（`/etc/hosts.allow`、`/etc/hosts.deny`）或安全软件是否放行 UPSCout 所在主机。
- 在已安装 apcupsd 客户端的机器上验证 NIS 是否可用：

  ```bash
  apcaccess -h <apcupsd-ip>
  ```

  正常会输出 UPS 状态。NIS 使用长度前缀的二进制帧协议，不能用 `echo status | nc` 测试。若 `apcaccess` 同样失败，则问题在 apcupsd 或网络侧；采集由容器主动外连，切换 bridge/host 网络通常不影响结果。

### 主从关系

- 主节点：通过 USB 连接 UPS 的机器；
- 从节点：`role = slave`，并填写 `master_host`（主节点 IP 或主机名）。

UPScout 会结合 `SERIALNO` 自动推断主从关系，并显示「推断 / 序列号一致 / 已确认 / 关联存疑 / 未匹配」等状态。推断结果可在详情页手动确认或解除。

### 电池健康

UPS 上报 `BATTDATE` / `BATTERY.DATE` 等电池安装日期时，详情页会显示安装日期与已使用月龄。也可以在添加或编辑 UPS 时手动填写电池安装日期（手动值优先于设备上报值）。

当电池月龄达到「设置 → 电池更换提醒」中的阈值（默认 36 个月，设为 0 可关闭）时，会产生「电池健康提醒」事件并推送通知；同一台 UPS 的提醒 7 天内不会重复发送。

### 告警规则

在 UPS 详情页的「告警规则」卡片中，可以针对以下指标创建规则：

| 指标 | 含义 | 单位 |
|---|---|---|
| `load` | 负载 | % |
| `itemp` | 内部温度 | °C |
| `linev` | 输入电压 | V |
| `timeleft` | 剩余续航 | 分钟 |
| `bcharge` | 电池电量 | % |

每条规则可选择高于（`gt`）或低于（`lt`）阈值触发，设置需要持续满足的秒数（0 表示立即触发）以及 `warning` / `critical` 级别。指标恢复到阈值以内后会自动产生恢复事件。规则默认仅对当前 UPS 生效；在「设置 → 全局告警规则」中可以创建对所有 UPS 生效的规则，单台专属规则仍在各自详情页管理。

### 通知

在「通知渠道」中添加渠道并设置最低通知级别与冷却时间。支持 ntfy、Gotify、Webhook、企业微信应用、企业微信机器人、Telegram、钉钉机器人、飞书机器人、Bark、PushPlus、Server酱 与 SMTP 邮件；钉钉与飞书可填写密钥启用加签/签名校验，Bark 支持自建服务器：

- 严重事件（断电、低电量、通信中断）不受冷却限制；
- 冷却按「渠道 + UPS + 事件类型」去重，发送成功后才记录；
- 每个渠道均可「测试通知」，未保存的配置也能直接测试；
- SMTP 邮件支持 STARTTLS（587）、SSL/TLS（465）与明文（25）三种模式，可填写多个收件人；建议使用邮箱服务商提供的 SMTP 授权码；
- 可在「设置 → 每日巡检摘要」开启每日定时摘要，汇总节点状态、近 24 小时事件与断电情况；摘要忽略最低级别与冷却限制，没有异常时也会明确说明；
- Token / Secret / 密码等密钥在接口返回时会脱敏为 `****` + 后 4 位。

### 告警静默

在 UPS 详情页点击「静默」，选择 1 小时 / 4 小时 / 24 小时 / 7 天并填写原因即可开启维护窗口。静默期间事件仍会记录，但不会经过任何通知渠道推送；到期后自动恢复，也可以随时手动取消。总览卡片会标记处于静默期的节点。

### API 与 Prometheus

外部程序可使用 `Authorization: Bearer <token>` 访问 API。Token 在「设置 → API Token」中创建，仅具备只读权限。

| 方法 | 路径 | 说明 |
|---|---|---|
| `POST` | `/api/v1/auth/login` | 登录 |
| `POST` | `/api/v1/auth/logout` | 退出 |
| `GET` | `/api/v1/auth/me` | 当前身份 |
| `PUT` | `/api/v1/auth/account` | 修改用户名 / 密码 |
| `GET` / `POST` | `/api/v1/ups` | UPS 列表 / 新增 |
| `PUT` / `DELETE` | `/api/v1/ups/{id}` | 修改 / 删除 |
| `POST` | `/api/v1/ups/{id}/link` | 确认或解除主从关联 |
| `POST` / `DELETE` | `/api/v1/ups/{id}/mute` | 开启（`minutes` / `reason`）或取消告警静默 |
| `GET` | `/api/v1/ups/{id}/samples` | 历史采样（`from` / `to` / `step=raw\|5m\|auto`） |
| `GET` | `/api/v1/ups/{id}/samples/export` | 按时间范围导出历史采样 CSV（`from` / `to` / `step=raw\|5m\|auto`） |
| `GET` / `POST` | `/api/v1/alerts` | 告警规则列表（`ups_id`，`scope=global` 仅返回全局规则）/ 新增 |
| `PUT` / `DELETE` | `/api/v1/alerts/{id}` | 修改 / 删除告警规则 |
| `GET` | `/api/v1/events` | 事件列表（`limit` / `before` / `level` / `ups_id`） |
| `GET` / `POST` | `/api/v1/channels` | 通知渠道 |
| `PUT` / `DELETE` | `/api/v1/channels/{id}` | 修改 / 删除渠道 |
| `POST` | `/api/v1/channels/test` | 测试通知 |
| `GET` / `PUT` | `/api/v1/settings` | 全局设置 |
| `GET` / `POST` | `/api/v1/tokens` | API Token |
| `DELETE` | `/api/v1/tokens/{id}` | 删除 Token |
| `GET` | `/api/v1/meta` | 版本与更新日志 |
| `GET` | `/healthz` | 健康检查 |
| `GET` | `/metrics` | Prometheus 指标 |

Prometheus 抓取示例：

```yaml
scrape_configs:
  - job_name: upscout
    metrics_path: /metrics
    static_configs:
      - targets: ["192.168.1.10:8080"]
```

### 数据保留

| 数据 | 默认保留 |
|---|---|
| 原始采样 | 7 天 |
| 5 分钟聚合 | 365 天 |
| 事件 | 最近 1000 条 / 180 天 |
| 登录会话 | 过期即删 |

保留策略可在设置页调整。备份时建议先停止容器，再复制整个 `data` 目录（包含 SQLite 的 `-wal` / `-shm` 文件）。

## 开发

依赖：Go 1.26+、Node.js 22+。

```bash
# 后端
go run ./cmd/upscout

# 前端（另一个终端）
cd web
npm install
npm run dev
```

开发服务器 `http://localhost:5173` 会将 `/api`、`/metrics`、`/healthz` 代理到 `http://127.0.0.1:8080`。本地调试可设置：

```bash
# Linux / macOS
ADMIN_PASSWORD=admin12345 DATA_DIR=./data go run ./cmd/upscout
```

```powershell
# Windows PowerShell
$env:ADMIN_PASSWORD="admin12345"; $env:DATA_DIR="./data"; go run ./cmd/upscout
```

常用命令：

```bash
go build ./...       # 编译后端
go test ./...        # 运行测试
cd web && npm run build
```

`scripts/build.sh` 会先构建前端，将产物复制到 `internal/web/dist`，再编译带版本信息的二进制到 `bin/upscout`；`scripts/dev.sh` 同时启动后端与 Vite。

## 项目结构

```
cmd/upscout/          程序入口
internal/api/         REST API、认证中间件、Prometheus 指标、静态资源
internal/auth/        Session、API Token、密码与登录限流
internal/collector/   NIS / NUT 采集、字段解析、状态机、主从推断、历史聚合
internal/notifier/    通知渠道适配器、冷却去重、测试发送
internal/store/       SQLite 迁移、采样、事件、设置、渠道
internal/version/     CHANGELOG 解析与版本信息
web/                  React + TypeScript + Vite + Tailwind CSS 前端
scripts/              本地构建与开发脚本
```

## 发布

推送 `v*` 标签会触发 GitHub Actions，单次构建 `linux/amd64` 与 `linux/arm64` 双架构镜像并推送到 GHCR：

```bash
git tag v1.0.11
git push origin v1.0.11
```

镜像标签由标签名自动生成，包括 `latest`、`1.0.11` 与 `1.0`，同一个多架构 manifest 一次产出，不会重复构建。两条构建链均固定在构建机架构执行，arm64 通过 `GOARCH` 交叉编译，不使用 QEMU 模拟。版本、提交号与构建时间通过 Docker build args 写入二进制。

发布前请同步确认：版本标签、`CHANGELOG.md` 中对应条目、README 功能说明；工作流会校验标签与 CHANGELOG 条目是否一致。

## 安全与限制

- apcupsd NIS 与 NUT 网络协议默认均为明文，仅建议在可信内网使用；跨网段请走 VPN 或反向代理隧道。
- 通知渠道密钥在数据库中未加密存储，请妥善保护宿主机数据目录。
- 登录失败按 IP 限流（1 分钟 5 次，锁定 5 分钟）；写接口校验 `Origin`。
- 容器以非 root 运行，无法修改 apcupsd 配置，也不读取宿主机文件。

## License

MIT
