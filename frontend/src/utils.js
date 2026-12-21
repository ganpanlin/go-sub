/**
 * utils.js — 通用工具函数（零依赖）
 */

/** 节流 */
export function throttle(fn, wait = 200) {
    let last = 0;
    let timer = null;
    return function (...args) {
        const now = Date.now();
        const remaining = wait - (now - last);
        if (remaining <= 0) {
            last = now;
            fn.apply(this, args);
        } else {
            clearTimeout(timer);
            timer = setTimeout(() => {
                last = Date.now();
                fn.apply(this, args);
            }, remaining);
        }
    };
}

/** 防抖 */
export function debounce(fn, wait = 300) {
    let timer = null;
    return function (...args) {
        clearTimeout(timer);
        timer = setTimeout(() => fn.apply(this, args), wait);
    };
}

/** 深拷贝（JSON 安全对象） */
export function deepClone(obj) {
    if (obj == null) return obj;
    return JSON.parse(JSON.stringify(obj));
}

/**
 * 格式化字节数
 * @param {number} bytes
 * @returns {string}
 */
export function formatBytes(bytes) {
    if (!Number.isFinite(bytes) || bytes < 0) return '-';
    const units = ['B', 'KB', 'MB', 'GB', 'TB'];
    let i = 0;
    let v = bytes;
    while (v >= 1024 && i < units.length - 1) {
        v /= 1024;
        i++;
    }
    return i === 0 ? `${v} ${units[i]}` : `${v.toFixed(1)} ${units[i]}`;
}

/**
 * 相对时间（xx秒/分钟/小时/天前）
 * @param {string|number|Date} time
 * @returns {string}
 */
export function timeAgo(time) {
    if (!time) return '-';
    const t = new Date(time).getTime();
    if (Number.isNaN(t)) return '-';
    const diff = Date.now() - t;
    if (diff < 0) return '刚刚';
    const sec = Math.floor(diff / 1000);
    if (sec < 60) return `${sec}秒前`;
    const min = Math.floor(sec / 60);
    if (min < 60) return `${min}分钟前`;
    const hour = Math.floor(min / 60);
    if (hour < 24) return `${hour}小时前`;
    const day = Math.floor(hour / 24);
    if (day < 30) return `${day}天前`;
    const d = new Date(t);
    const pad = n => String(n).padStart(2, '0');
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
}

/**
 * 格式化日期时间
 * @param {string|number|Date} time
 * @returns {string} YYYY-MM-DD HH:mm:ss
 */
export function formatTime(time) {
    if (!time) return '-';
    const d = new Date(time);
    if (Number.isNaN(d.getTime())) return '-';
    const pad = n => String(n).padStart(2, '0');
    return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ` +
        `${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}

/**
 * 从订阅链接中提取显示域名（去掉协议、参数、路径）
 * @param {string} url
 * @returns {string}
 */
export function urlHost(url) {
    if (!url) return '-';
    try {
        const u = new URL(url);
        return u.host;
    } catch {
        // 非标准 URL，手动截取
        const m = String(url).match(/^https?:\/\/([^/?#]+)/i);
        return m ? m[1] : String(url).slice(0, 24);
    }
}

/**
 * 截断字符串
 */
export function truncate(str, n = 40) {
    const s = String(str ?? '');
    return s.length > n ? s.slice(0, n) + '…' : s;
}

/**
 * 复制文本到剪贴板（含降级方案）
 * @returns {Promise<boolean>}
 */
export async function copyText(text) {
    try {
        if (navigator.clipboard && window.isSecureContext) {
            await navigator.clipboard.writeText(text);
            return true;
        }
    } catch { /* 降级 */ }
    // textarea 降级方案
    const ta = document.createElement('textarea');
    ta.value = text;
    ta.style.position = 'fixed';
    ta.style.opacity = '0';
    document.body.appendChild(ta);
    ta.select();
    let ok = false;
    try {
        ok = document.execCommand('copy');
    } catch { ok = false; }
    document.body.removeChild(ta);
    return ok;
}

/**
 * 下载文本为文件
 */
export function downloadText(filename, text) {
    const blob = new Blob([text], { type: 'text/plain;charset=utf-8' });
    const a = document.createElement('a');
    a.href = URL.createObjectURL(blob);
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    document.body.removeChild(a);
    setTimeout(() => URL.revokeObjectURL(a.href), 1000);
}

/**
 * 触发 Vue 响应式更新的数组/对象替换辅助
 */
export function replaceArray(target, source) {
    target.splice(0, target.length, ...(source || []));
}

/**
 * 简易事件总线（替代被移除的 Vue 2 全局 bus）
 */
export function createBus() {
    const map = new Map();
    return {
        on(event, fn) {
            if (!map.has(event)) map.set(event, new Set());
            map.get(event).add(fn);
            return () => map.get(event)?.delete(fn);
        },
        emit(event, ...args) {
            map.get(event)?.forEach(fn => {
                try { fn(...args); } catch (e) { console.error(e); }
            });
        },
        off(event, fn) {
            map.get(event)?.delete(fn);
        }
    };
}

/**
 * 生成简易唯一 id
 */
let uidSeed = Date.now();
export function uid(prefix = 'id') {
    return `${prefix}-${(uidSeed++).toString(36)}-${Math.random().toString(36).slice(2, 7)}`;
}

/**
 * 按节点名识别地区 → 国旗 emoji
 */
const FLAG_MAP = [
    ['香港', '🇭🇰'], ['HK', '🇭🇰'], ['Hong Kong', '🇭🇰'],
    ['台湾', '🇹🇼'], ['TW', '🇹🇼'], ['Taiwan', '🇹🇼'],
    ['日本', '🇯🇵'], ['JP', '🇯🇵'], ['Japan', '🇯🇵'],
    ['韩国', '🇰🇷'], ['KR', '🇰🇷'], ['Korea', '🇰🇷'],
    ['新加坡', '🇸🇬'], ['SG', '🇸🇬'], ['Singapore', '🇸🇬'],
    ['美国', '🇺🇸'], ['US', '🇺🇸'], ['United States', '🇺🇸'],
    ['英国', '🇬🇧'], ['UK', '🇬🇧'], ['GB', '🇬🇧'],
    ['德国', '🇩🇪'], ['DE', '🇩🇪'],
    ['法国', '🇫🇷'], ['FR', '🇫🇷'],
    ['加拿大', '🇨🇦'], ['CA', '🇨🇦'],
    ['澳大利亚', '🇦🇺'], ['AU', '🇦🇺'],
    ['俄罗斯', '🇷🇺'], ['RU', '🇷🇺'],
    ['印度', '🇮🇳'], ['IN', '🇮🇳'],
    ['土耳其', '🇹🇷'], ['TR', '🇹🇷'],
    ['巴西', '🇧🇷'], ['BR', '🇧🇷'],
    ['荷兰', '🇳🇱'], ['NL', '🇳🇱'],
    ['马来西亚', '🇲🇾'], ['MY', '🇲🇾'],
    ['泰国', '🇹🇭'], ['TH', '🇹🇭'],
    ['菲律宾', '🇵🇭'], ['PH', '🇵🇭'],
    ['越南', '🇻🇳'], ['VN', '🇻🇳'],
    ['印尼', '🇮🇩'], ['ID', '🇮🇩'],
    ['阿根廷', '🇦🇷'], ['AR', '🇦🇷'],
    ['意大利', '🇮🇹'], ['IT', '🇮🇹'],
    ['西班牙', '🇪🇸'], ['ES', '🇪🇸'],
    ['瑞士', '🇨🇭'], ['CH', '🇨🇭'],
    ['瑞典', '🇸🇪'], ['SE', '🇸🇪'],
    ['澳门', '🇲🇴'], ['MO', '🇲🇴'],
    ['中国', '🇨🇳'], ['CN', '🇨🇳']
];

export function flagOf(name) {
    const s = String(name || '');
    for (const [kw, flag] of FLAG_MAP) {
        if (s.includes(kw)) return flag;
    }
    return '🌐';
}
