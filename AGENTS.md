# AGENTS.md — ProxyFilter 项目指南

## 项目概述

ProxyFilter 是一个代理订阅聚合管理系统，Go 后端 + Vue 2 组件化前端。

核心功能：聚合多个代理订阅源 → 去重/过滤/重命名 → 按分流规则生成 Clash/Surge/Loon/sing-box 等客户端配置。

## 快速启动

```bash
# 后端（开发模式）
cd /mnt/d/documents/idea/go-sub
go run ./cmd/proxy-filter

# 前端开发（Vite dev server，代理 /api、/sub 到 8080）
cd frontend && npm install && npm run dev    # http://localhost:5173

# 前端生产构建（输出 frontend/dist，Go 静态托管需指向 frontend/dist）
cd frontend && npm run build

# Docker（多阶段：node 前端构建 → go 编译 → alpine 运行）
docker compose up --build -d
```

启动后访问 `http://localhost:8080`，首次需设置密码。

## 项目结构

```
go-sub/
├── cmd/
│   └── proxy-filter/main.go          # 入口，优雅关闭
├── internal/
│   ├── appconfig/config.go            # 应用配置（端口、路径、超时）
│   ├── auth/                          # JWT 鉴权
│   ├── cache/cache.go                 # 内存+磁盘缓存
│   ├── converter/                     # 输出格式转换器
│   │   ├── converter.go              # 注册表 + 工具函数
│   │   ├── clash.go                  # Clash/Mihomo YAML
│   │   ├── surge.go                  # Surge
│   │   ├── quantumult.go             # Quantumult X
│   │   ├── loon.go                   # Loon
│   │   ├── singbox.go               # sing-box JSON
│   │   └── base64.go                 # Base64 URI 列表
│   ├── datastore/datastore.go         # JSON 文件读写
│   ├── geoip/geoip.go                # IP 区域检测
│   ├── handler/                       # HTTP 处理器
│   │   ├── auth.go                   # 登录/登出/注册/改密
│   │   ├── source.go                 # 订阅源列表（异步缓存加载）
│   │   ├── source_management.go      # 订阅源 CRUD
│   │   ├── source_refresh.go         # 全量刷新
│   │   ├── source_data.go            # 查看源节点数据
│   │   ├── source_status.go          # 源状态内存追踪
│   │   ├── test.go                   # 测试单个源
│   │   ├── healthcheck.go            # 节点 TCP 健康检测
│   │   ├── profile.go                # 聚合订阅 CRUD
│   │   ├── routing.go                # 分流规则 CRUD + catalog
│   │   ├── ruleset.go                # 自定义规则集 CRUD
│   │   ├── sub.go                    # 订阅输出 /sub/{token} + 模拟预览
│   │   ├── stats.go                  # 访问统计查询
│   │   ├── config_io.go              # 配置导入/导出
│   │   ├── filter.go                 # 兼容旧 /filter 端点
│   │   ├── geoip.go                  # GeoIP 查询
│   │   ├── health.go                 # 服务健康检查
│   │   ├── version.go                # 版本信息
│   │   └── yaml_helpers.go           # YAML 序列化工具
│   ├── healthcheck/                   # TCP 连通性检测
│   ├── middleware/
│   │   ├── api_response.go           # 统一 {code,msg,data} 响应
│   │   ├── cors.go                   # CORS
│   │   ├── logging.go                # 请求日志（slog）
│   │   └── ratelimit.go              # IP 限流
│   ├── parser/                        # YAML/URI 解析
│   ├── pipeline/pipeline.go           # 核心管线：fetch → dedup → filter → routing
│   ├── provider/provider.go           # HTTP 请求 + 缓存 + 重试 + TLS 降级
│   ├── proxy/                         # 节点区域识别 + 重命名
│   ├── router/router.go               # 路由注册（gorilla/mux）
│   ├── routing/                       # 分流规则
│   │   ├── routing.go                # CRUD
│   │   ├── engine.go                 # BuildConfig 生成 proxy-groups + rules
│   │   └── catalog.go                # 内置规则目录（12分类58条）
│   ├── rule/                          # 聚合订阅 Profile
│   │   ├── rule.go                   # Profile 管理
│   │   └── engine.go                 # JS 脚本引擎（goja）
│   ├── ruleset/ruleset.go             # 自定义规则集 CRUD
│   ├── scheduler/scheduler.go         # 定时刷新
│   ├── settings/settings.go           # 设置迁移
│   ├── source/source.go               # 订阅源数据模型
│   ├── stats/stats.go                 # 访问统计（内存 ring buffer）
│   └── version/version.go             # 版本信息
├── frontend/                          # Vite + Vue 2.7 + Element UI（npm 工程，非 CDN）
│   ├── package.json                   # vue@2.7 / element-ui@2.15 / axios@1.7；vite@5 + @vitejs/plugin-vue2
│   ├── vite.config.js                 # alias @→src；manualChunks(vendor/element/axios)；dev 5173 代理 /api、/sub→8080
│   ├── index.html                     # Vite 入口（含暗色主题预载内联脚本，避免闪烁）
│   ├── src/
│   │   ├── main.js                    # 入口：Element UI 全量引入（size: small）、bindUI、全局组件注册、挂载
│   │   ├── App.vue                    # 布局外壳、页签切换、主题切换、改密对话框
│   │   ├── http.js                    # axios 实例 + JWT + 统一 {code,msg,data} 解包与错误提示（bindUI）
│   │   ├── api.js                     # 各后端 API 分组封装（authApi/sourceApi/…）
│   │   ├── store.js                   # 全局状态：Vue.observable 单例 + action（主题/鉴权/数据加载）
│   │   ├── utils.js                   # 纯工具（formatTime/flagOf/downloadText/copyText 等）
│   │   ├── styles/
│   │   │   ├── index.css              # 样式入口（按层叠顺序 @import）
│   │   │   ├── tokens.css             # 设计令牌（颜色/圆角/阴影，dark 类切换暗色）
│   │   │   ├── base.css               # reset + 基础元素
│   │   │   ├── layout.css             # 外壳/顶栏/页签/登录页/卡片网格
│   │   │   ├── components.css         # 通用部件（工具栏/表格/节点列表/统计卡）
│   │   │   └── element-overrides.css  # Element UI 覆盖（在 Element 样式之后加载）
│   │   └── components/
│   │       ├── ui.js                  # registerGlobalComponents（pf-badge/pf-empty/pf-stat/pf-copy）
│   │       ├── PfBadge.vue / PfEmpty.vue / PfStat.vue / PfCopy.vue
│   │       ├── LoginPanel.vue         # 登录/首次设置面板
│   │       ├── SourceList.vue         # 订阅源 tab
│   │       ├── ProfileList.vue        # 聚合订阅 tab + 节点预览 + 健康检测轮询 + 访问统计
│   │       ├── Routing.vue            # 分流规则 tab + 内置目录 + 模板
│   │       └── ConfigIo.vue           # 配置导入/导出 tab
│   └── dist/                          # 构建产物（git 忽略；Go/Docker 托管此目录）
├── data/                              # 运行时数据（git 忽略）
├── default-data/                      # 默认数据模板
├── docker-compose.yml                 # .env 可配端口/内存/TTL（模板 .env.example）
├── Dockerfile                         # 多阶段 + OCI labels + 版本注入
├── scripts/
│   ├── docker-entrypoint.sh           # 容器入口（首启拷默认数据，默认 frontend-dir=dist）
│   └── update.sh                      # 一键升级：pull→build(注入git版本)→up→健康检查（--backup/--no-pull/--check）
├── docs/deploy.md                     # 部署指南（Docker/二进制/升级/回滚）
└── config.example.json
```

## 架构要点

### 数据流

```
用户请求 /sub/{token}
  → 查缓存（命中则直接返回）
  → 查 stale 缓存（命中则返回旧数据，后台异步刷新）
  → pipeline.RunCtx(ctx, profile)
      → 并发获取所有订阅源（最多8并发，支持 context 取消）
      → TLS 证书失败自动跳过验证重试
      → 网络错误自动重试（5xx 重试，4xx 不重试）
      → 去重 + 验证
      → JS 脚本引擎过滤/重命名
      → routing.BuildConfig 生成分流规则
  → converter 转为目标格式
  → 记录访问统计
  → 写缓存 + 返回
```

### 认证

- JWT（HS256），24 小时有效期
- 白名单：`/api/health`、`/api/auth/*`、`/sub/{token}`

### API 响应

所有 `/api/*` 统一包装：`{"code": 0, "msg": "ok", "data": ...}`

### 前端

- 原生 ES modules（`<script type="module">`），零构建工具；Vue 2 + Element UI 经 CDN 全局加载
- `js/vendor.js` 把 CDN 全局桥接为 ES module 导出，所有文件从这里 import Vue/ElementUI/axios
- 全局状态在 `js/store.js`：`store.state`（Vue.observable）+ action 函数，组件经 props/事件或直接 import 使用，不再依赖 `$root`
- 网络层分层：`http.js`（axios 实例、JWT 注入、统一解包/错误提示/401 登出）→ `api.js`（按后端域分组的 api 对象）
- 组件间共享工具在 `js/utils.js`；CSS 按职责拆分在 `styles/`，设计令牌集中在 `tokens.css`
- 暗色模式：`html.dark` 类切换，index.html 头部内联脚本提前应用避免闪烁，store.initTheme 跟随系统变化

## 编码规范

### Go

- 包名小写无下划线：`routing`, `provider`, `pipeline`
- Handler 命名：`XxxHandler`
- 日志用 `log/slog`（结构化），不用 `log.Printf`
- 缓存用 `cache.Get()` / `cache.Set()` / `cache.SetWithDisk()`
- 并发用 `sync.WaitGroup` + channel 限流

### 前端

- 组件定义：SFC 单文件组件（`<template>/<script>`），在 `frontend/src/components/`；构建用 Vite
- 网络请求一律 import `api.js` 的分组 API，不要直接用 axios；错误提示已由 http.js 统一处理，catch 块留空即可
- 全局状态读写走 `store.js`（直接 `import { store }`，不依赖 `$root`）
- 新 CSS 类先查 `src/styles/` 现有令牌与工具类（`dim`、`pf-*`），避免内联样式
- 开发热更：`cd frontend && npm run dev`（代理 /api、/sub 到 8080）；提交前 `npm run build`；语法检查可用 `node --check`

## 常见任务

### 添加新的 API 端点

1. 在 `internal/handler/` 新建或编辑 handler 文件
2. 在 `internal/router/router.go` 注册路由
3. 如需鉴权，走默认的 auth.Middleware（白名单外自动检查 JWT）

### 添加新的输出格式

1. 在 `internal/converter/` 新建文件实现 `Converter` 接口
2. 在 `converter.go` 的 `init()` 中注册

### 修改前端

- SFC 组件在 `frontend/src/components/`，注册入口 `frontend/src/main.js`
- 状态与动作在 `frontend/src/store.js`，API 封装在 `frontend/src/api.js`
- 样式在 `frontend/src/styles/`，经 `index.css` 按 tokens → base → layout → components → element-overrides 顺序引入
- 开发用 `npm run dev`，提交前 `npm run build`
