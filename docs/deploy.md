# ProxyFilter 部署指南

## 方式一：Docker Compose（推荐）

```bash
# 首次部署
docker compose up -d --build

# 查看日志
docker compose logs -f

# 停止
docker compose down          # 数据在 ./data/，不会丢失
```

启动后访问 `http://<host>:8080`，首次需设置管理员密码。

### 数据持久化

所有状态保存在宿主机 `./data/` 目录（挂载到容器 `/app/data`）：

| 文件 | 内容 |
|------|------|
| `auth.json` | 管理员账户（bcrypt） |
| `sources.json` | 订阅源列表 |
| `profiles.json` | 聚合订阅 |
| `routing.json` | 分流规则 |
| `rulesets.json` | 自定义规则集 |
| `stats.json` | 访问统计 |
| `cache/` | 订阅内容磁盘缓存 |

备份 = 停服后拷贝 `data/` 目录（或用前端「配置导入/导出」导出 JSON）。

### 环境变量

| 变量 | 默认 | 说明 |
|------|------|------|
| `PORT` | 8080 | 监听端口 |
| `DATA_DIR` | /app/data | 数据目录 |
| `HTTP_TIMEOUT` | 10 | 拉取订阅超时（秒） |
| `CACHE_TTL` | 60 | 订阅缓存 TTL（分钟） |
| `FILTER_CACHE_TTL` | 10 | 过滤结果缓存 TTL（分钟） |

### 端口修改

编辑 `docker-compose.yml`：

```yaml
ports:
  - "9000:8080"    # 宿主机 9000 → 容器 8080
```

## 方式二：二进制部署（无 Docker）

```bash
# 1. 构建前端（需要 Node 18+）
cd frontend && npm ci && npm run build && cd ..

# 2. 编译后端（需要 Go 1.22+，依赖在 vendor/ 无需外网）
CGO_ENABLED=0 go build -mod=vendor -trimpath \
  -ldflags="-s -w -X go-sub/internal/version.Version=$(git describe --tags --always 2>/dev/null || echo dev)" \
  -o proxy-filter ./cmd/proxy-filter

# 3. 运行（默认托管 frontend/dist）
./proxy-filter -port 8080 -data-dir data -frontend-dir frontend/dist
```

## 升级更新

### Docker 部署升级

```bash
./scripts/update.sh           # 拉取最新代码 → 重建镜像 → 滚动重启
./scripts/update.sh --backup  # 同上，升级前自动备份 ./data
./scripts/update.sh --no-pull # 跳过 git pull，用当前代码重建
```

脚本流程：检查工作区 → （可选）备份 data → git pull → docker compose build（注入 git 版本号）→ up -d → 健康检查 → 输出版本号。

### 二进制部署升级

1. 备份 `data/` 目录
2. 替换 `proxy-filter` 二进制（前端有改动时重新 `npm run build`）
3. 重启进程；数据格式由程序内置迁移逻辑自动处理（`internal/settings`）

### 回滚

```bash
git checkout <上一个tag或commit>
./scripts/update.sh --no-pull
# 如数据损坏：先恢复 data/ 备份再执行
```

### 版本查看

- 界面：顶栏头像菜单 → 「关于」显示当前版本
- API：`GET /api/version` → `{"version": "...", "commit": "...", "build_time": "..."}`
- 容器：`docker exec proxy-filter /app/proxy-filter -version 2>/dev/null || docker compose logs | grep version`

## 健康检查

容器内置 HEALTHCHECK（30s 间隔探测 `/api/health`），查看状态：

```bash
docker inspect --format='{{.State.Health.Status}}' proxy-filter
```

`healthy` = 正常；连续失败会标记 `unhealthy`（服务本身不会被自动重启，可配合 `autoheal` 等方案按需处理）。

## 构建细节

- 多阶段构建：`node:22-alpine` 构建前端 → `golang:1.25-alpine` 离线编译后端（`-mod=vendor`，含 mihomo 测速内核，无需访问 Go 模块代理）→ `alpine:3.22` 运行（仅 ca-certificates + tzdata）
- 版本号注入：构建时自动读取 `git describe --tags --always` 写入二进制（`scripts/update.sh` 已处理；手动 `docker compose build` 时 build args 默认 `local`）
- `.dockerignore` 已排除 `data/`、`frontend/node_modules` 等运行时与无关内容，镜像只包含源码

## 国内部署 / 国外部署的网络适配

两个经典的部署两难，本项目都提供了配置项解决（都在 `config.json`，改完重启生效）：

### 问题一：国内部署拉不到订阅源

国内服务器直连 GitHub/境外订阅站大概率被墙。两种解法：

**方案 A（推荐）：配置出站代理 `fetch_proxy`**

```json
{
  "fetch_proxy": "socks5h://127.0.0.1:7890"
}
```

- 支持 `http://`、`https://`、`socks5://`、`socks5h://`（域名解析也走代理，推荐）
- 配置后**所有订阅源拉取**（含定时刷新、后台 stale 刷新、测试拉取）都走该代理
- 本机任何能翻墙的客户端（clash/v2ray 的混合端口）都可以充当这个代理
- 不配置时回退到标准 `HTTP_PROXY` / `HTTPS_PROXY` 环境变量（Docker 部署可直接在 compose 里加 environment）

**方案 B：使用国内可达的订阅源**
机场若提供国内 CDN/中转订阅地址，直接添加即可，无需代理。

### 问题二：国外部署测不了（国内）节点延迟

`url` 模式默认探针是 `http://www.gstatic.com/generate_204` —— **从节点出口发起请求**：

- 国外部署 + 国外节点：探针可达，测的是翻墙链路 ✅
- 国外部署 + 国内中转/回国节点：出口在国内，访问 gstatic 反而不通 → 误报超时 ❌

**解决：`url` 参数支持 `auto` 自动探针**（定时检测已默认启用）：

```json
{
  "health_test_url": "http://www.gstatic.com/generate_204",
  "health_test_url_cn": "http://connect.rom.miui.com/generate_204"
}
```

- 手动检测（前端「延迟检测」）传 `"url": "auto"`，或留空使用全局默认
- `auto` 模式按节点区域自动选择探针：HK/MO/TW/CN 入口节点走国内探针（小米 connect 204），其他节点走默认探针
- 也可手动指定任意探针 URL 覆盖

**TCP 模式说明**：`tcp` 只测「本服务器 → 节点入口 IP:端口」的握手，国内外部署都只对本国入口有意义；判断节点真正可用性请用 `url` 模式（内嵌 mihomo 内核，从节点出口发完整 HTTP 请求）。

### 配置项汇总（config.json）

| 键 | 默认 | 说明 |
|---|---|---|
| `fetch_proxy` | 空 | 拉订阅的出站代理 URL；空 = 直连（或 HTTP_PROXY 环境变量） |
| `health_test_url` | gstatic 204 | url 模式默认探针（测翻墙链路） |
| `health_test_url_cn` | 小米 connect 204 | auto 模式下国内入口节点用的探针（测国内链路） |
