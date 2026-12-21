#!/usr/bin/env bash
#
# update.sh — ProxyFilter Docker 部署一键升级脚本
#
# 用法：
#   ./scripts/update.sh              # 标准升级：git pull → build → up -d → 健康检查
#   ./scripts/update.sh --backup     # 升级前先备份 data/ 到 backups/
#   ./scripts/update.sh --no-pull    # 跳过 git pull，用当前工作区代码重建
#   ./scripts/update.sh --check      # 只检查远端是否有更新，不执行升级
#
set -euo pipefail

cd "$(dirname "$0")/.."
ROOT_DIR="$(pwd)"

# ---------- 颜色 ----------
if [ -t 1 ]; then
    C_G="\033[32m"; C_Y="\033[33m"; C_R="\033[31m"; C_B="\033[36m"; C_0="\033[0m"
else
    C_G=""; C_Y=""; C_R=""; C_B=""; C_0=""
fi
info()  { echo -e "${C_B}[info]${C_0}  $*"; }
ok()    { echo -e "${C_G}[ok]${C_0}    $*"; }
warn()  { echo -e "${C_Y}[warn]${C_0}  $*"; }
fail()  { echo -e "${C_R}[fail]${C_0}  $*"; exit 1; }

# ---------- 参数解析 ----------
DO_BACKUP=0
DO_PULL=1
CHECK_ONLY=0
for arg in "$@"; do
    case "$arg" in
        --backup)  DO_BACKUP=1 ;;
        --no-pull) DO_PULL=0 ;;
        --check)   CHECK_ONLY=1 ;;
        -h|--help) grep '^#' "$0" | sed 's/^# \{0,1\}//' | head -12; exit 0 ;;
        *) warn "未知参数 $arg，忽略" ;;
    esac
done

# ---------- 前置检查 ----------
command -v docker >/dev/null 2>&1 || fail "未找到 docker 命令"
docker compose version >/dev/null 2>&1 || fail "未找到 docker compose 插件（需要 Docker 20.10+）"
[ -f docker-compose.yml ] || fail "请在项目根目录运行（未找到 docker-compose.yml）"

# git pull 前检查工作区
GIT_DIRTY=$(git status --porcelain 2>/dev/null | grep -v '^??' | head -1 || true)
if [ -n "$GIT_DIRTY" ] && [ "$DO_PULL" = "1" ]; then
    warn "工作区有未提交的修改，git pull 可能产生冲突："
    git status --short | grep -v '^??' | head -8
    printf "继续？[y/N] "
    read -r answer
    [ "${answer:-n}" = "y" ] || fail "已取消（可用 --no-pull 跳过拉取）"
fi

# ---------- check 模式：只看远端有没有更新 ----------
if [ "$CHECK_ONLY" = "1" ]; then
    git fetch --quiet origin 2>/dev/null || fail "git fetch 失败（检查网络 / remote 配置）"
    LOCAL=$(git rev-parse HEAD)
    REMOTE=$(git rev-parse "@{u}" 2>/dev/null || echo "")
    if [ -z "$REMOTE" ]; then
        fail "当前分支没有设置上游，无法比较（git branch --set-upstream-to=origin/main）"
    fi
    BEHIND=$(git rev-list --count "HEAD..@{u}")
    if [ "$BEHIND" = "0" ]; then
        ok "已是最新版本（$(git log -1 --format='%h %s' | cut -c1-60)）"
    else
        info "远端有 ${BEHIND} 个新提交："
        git log --oneline "HEAD..@{u}" | head -10
        echo
        info "执行 ./scripts/update.sh 开始升级"
    fi
    exit 0
fi

# ---------- 备份 ----------
if [ "$DO_BACKUP" = "1" ]; then
    BACKUP_DIR="$ROOT_DIR/backups"
    mkdir -p "$BACKUP_DIR"
    STAMP=$(date +%Y%m%d-%H%M%S)
    info "备份 data/ → backups/data-$STAMP.tar.gz"
    if docker compose ps --status running 2>/dev/null | grep -q proxy-filter; then
        warn "建议升级前停止服务以保证数据一致性（也可直接热备份）"
    fi
    tar -czf "$BACKUP_DIR/data-$STAMP.tar.gz" -C "$ROOT_DIR" data 2>/dev/null \
        || warn "data/ 备份失败（目录不存在？）"
    [ -f "$BACKUP_DIR/data-$STAMP.tar.gz" ] && ok "备份完成 backups/data-$STAMP.tar.gz"
    # 只保留最近 10 份
    ls -1t "$BACKUP_DIR"/data-*.tar.gz 2>/dev/null | tail -n +11 | xargs -r rm -f
fi

# ---------- 拉取代码 ----------
if [ "$DO_PULL" = "1" ]; then
    info "git pull ..."
    OLD_COMMIT=$(git rev-parse --short HEAD)
    git pull --ff-only origin "$(git rev-parse --abbrev-ref HEAD)" \
        || fail "git pull 失败（有本地提交冲突？先处理再升级）"
    NEW_COMMIT=$(git rev-parse --short HEAD)
    if [ "$OLD_COMMIT" = "$NEW_COMMIT" ]; then
        ok "代码已是最新（$NEW_COMMIT），继续重建镜像"
    else
        ok "代码更新 $OLD_COMMIT → $NEW_COMMIT"
        git log --oneline "$OLD_COMMIT..$NEW_COMMIT" | head -10
    fi
else
    info "跳过 git pull（--no-pull）"
fi

# ---------- 注入版本号 ----------
VERSION=$(git describe --tags --always --dirty 2>/dev/null || echo "dev")
COMMIT=$(git rev-parse --short HEAD 2>/dev/null || echo "unknown")
BUILD_TIME=$(date -u +%Y-%m-%dT%H:%M:%SZ)
info "构建版本：version=$VERSION commit=$COMMIT"

# ---------- 构建并启动 ----------
info "docker compose build（前端 npm build + 后端 go build，首次较慢）..."
docker compose build --build-arg VERSION="$VERSION" \
                     --build-arg COMMIT="$COMMIT" \
                     --build-arg BUILD_TIME="$BUILD_TIME"

info "重启容器 ..."
docker compose up -d

# ---------- 健康检查 ----------
info "等待服务健康 ..."
PORT=$(docker compose port proxy-filter 8080 2>/dev/null | sed 's/.*://')
PORT="${PORT:-8080}"
for i in $(seq 1 30); do
    if curl -sf "http://127.0.0.1:${PORT}/api/health" >/dev/null 2>&1; then
        ok "服务健康：http://127.0.0.1:${PORT}"
        # 打印运行版本
        RUNNING=$(curl -sf "http://127.0.0.1:${PORT}/api/version" 2>/dev/null | grep -o '"version":"[^"]*"' | cut -d'"' -f4 || echo "?")
        ok "运行版本：$RUNNING (commit $COMMIT)"
        exit 0
    fi
    sleep 2
done

fail "健康检查超时（60s），查看日志：docker compose logs --tail 50 proxy-filter"
