'use strict';

/* ------------------------------------------------------------------ *
 * Hush dashboard — dependency-free vanilla JS.
 * All dynamic strings pass through esc() before touching innerHTML.
 * ------------------------------------------------------------------ */

const TOKEN = document.querySelector('meta[name="hush-token"]').content;
const $ = (sel, root = document) => root.querySelector(sel);
const $$ = (sel, root = document) => Array.from(root.querySelectorAll(sel));

const ICONS = {
  arrowUpRight: '<path d="M7 17 17 7"/><path d="M8 7h9v9"/>',
  arrowRight: '<path d="M5 12h14"/><path d="m13 6 6 6-6 6"/>',
  pause: '<rect x="7" y="6" width="3.2" height="12" rx="1" fill="currentColor" stroke="none"/><rect x="13.8" y="6" width="3.2" height="12" rx="1" fill="currentColor" stroke="none"/>',
  play: '<path d="M8 5.5v13l10.5-6.5L8 5.5Z" fill="currentColor" stroke="none"/>',
  layers: '<path d="M12 3 3 7.5 12 12l9-4.5L12 3Z"/><path d="m3 12 9 4.5 9-4.5"/><path d="m3 16.5 9 4.5 9-4.5"/>',
  activity: '<path d="M3 12h4l2.2-6 4.2 12 2.3-6H21"/>',
  shield: '<path d="M12 3 5 6v5.3c0 4.2 2.8 7.5 7 9.7 4.2-2.2 7-5.5 7-9.7V6l-7-3Z"/><path d="m9 12 2.1 2.1L15.2 10"/>',
  clock: '<circle cx="12" cy="12" r="8.5"/><path d="M12 7.5V12l3 1.8"/>',
  refresh: '<path d="M20 11a8 8 0 1 0-2.35 5.65"/><path d="M20 4v7h-7"/>',
  search: '<circle cx="11" cy="11" r="6.5"/><path d="m16 16 4.2 4.2"/>',
  x: '<path d="m6 6 12 12M18 6 6 18"/>',
  trash: '<path d="M4 7h16"/><path d="M9 7V5.5A1.5 1.5 0 0 1 10.5 4h3A1.5 1.5 0 0 1 15 5.5V7"/><path d="M6.5 7l.8 11.2A2 2 0 0 0 9.3 20h5.4a2 2 0 0 0 2-1.8L17.5 7"/><path d="M10 11v5M14 11v5"/>',
  external: '<path d="M14 4h6v6"/><path d="M20 4 10 14"/><path d="M18 14v4a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h4"/>',
  folder: '<path d="M3.5 7.5A2 2 0 0 1 5.5 5.5h4l2 2.2h7a2 2 0 0 1 2 2V17a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2V7.5Z"/>',
  info: '<circle cx="12" cy="12" r="9"/><path d="M12 11v5"/><path d="M12 7.8h.01"/>',
  alert: '<path d="M12 9v4"/><path d="M12 17h.01"/><path d="M10.3 3.9 2.6 17.2A2 2 0 0 0 4.3 20h15.4a2 2 0 0 0 1.7-2.8L13.7 3.9a2 2 0 0 0-3.4 0Z"/>',
  alertCircle: '<circle cx="12" cy="12" r="9"/><path d="M12 7.8v4.6"/><path d="M12 16.2h.01"/>',
  checkCircle: '<circle cx="12" cy="12" r="9"/><path d="m8.2 12.2 2.5 2.5 5.2-5.4"/>',
  wifi: '<path d="M4 9.5a12 12 0 0 1 16 0"/><path d="M7 13a7.7 7.7 0 0 1 10 0"/><path d="M10 16.3a3.2 3.2 0 0 1 4 0"/><circle cx="12" cy="19.2" r=".7" fill="currentColor" stroke="none"/>',
  globe: '<circle cx="12" cy="12" r="8.5"/><path d="M3.8 12h16.4"/><path d="M12 3.5c2.6 2.4 3.8 5.3 3.8 8.5s-1.2 6.1-3.8 8.5c-2.6-2.4-3.8-5.3-3.8-8.5S9.4 5.9 12 3.5Z"/>',
  bolt: '<path d="m13 3-7.5 10H11l-1 8 7.5-10H12l1-8Z"/>',
  power: '<path d="M12 3.5v8"/><path d="M7 6.6a8 8 0 1 0 10 0"/>',
  monitor: '<rect x="3" y="4" width="18" height="12.5" rx="2.2"/><path d="M8.5 20h7"/><path d="M12 16.5V20"/>',
  slash: '<circle cx="12" cy="12" r="8.5"/><path d="m6.2 6.2 11.6 11.6"/>',
  mouse: '<rect x="7" y="3" width="10" height="18" rx="5"/><path d="M12 7v3"/>',
  command: '<path d="M9 6a2 2 0 1 0-2 2v8a2 2 0 1 0 2 2h6a2 2 0 1 0 2-2V8a2 2 0 1 0-2-2H9Z"/><path d="M9 8h6v8H9z"/>',
};

function icon(name, size = 16, cls = '') {
  return `<svg class="${cls}" viewBox="0 0 24 24" width="${size}" height="${size}" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${ICONS[name] || ''}</svg>`;
}

function esc(value) {
  return String(value == null ? '' : value)
    .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;').replace(/'/g, '&#39;');
}

const fmtNum = new Intl.NumberFormat('zh-CN');
const num = (n) => fmtNum.format(Number(n) || 0);
const pct = (part, total) => {
  if (!total) return '0%';
  const r = (part / total) * 100;
  if (r > 0 && r < 1) return '<1%';
  return (r >= 10 ? Math.round(r) : r.toFixed(1).replace(/\.0$/, '')) + '%';
};
const fmtHM = (d) => new Date(d).toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit', hour12: false });
const fmtFull = (iso) => {
  const d = new Date(iso);
  if (isNaN(d)) return '';
  return d.toLocaleString('zh-CN', { month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false });
};
const fmtRelative = (iso) => {
  const t = new Date(iso).getTime();
  if (isNaN(t)) return '';
  const diff = Math.max(0, Date.now() - t);
  if (diff < 5000) return '刚刚';
  if (diff < 60000) return Math.floor(diff / 1000) + ' 秒前';
  if (diff < 3600000) return Math.floor(diff / 60000) + ' 分钟前';
  if (diff < 86400000) return Math.floor(diff / 3600000) + ' 小时前';
  return new Date(t).toLocaleDateString('zh-CN', { month: 'numeric', day: 'numeric' });
};
const fmtDay = (iso) => {
  if (!iso) return '尚未更新';
  const d = new Date(iso);
  if (isNaN(d)) return '尚未更新';
  const now = new Date();
  const sameDay = d.toDateString() === now.toDateString();
  const y = new Date(now.getTime() - 86400000);
  const yesterday = d.toDateString() === y.toDateString();
  if (sameDay) return '今天 ' + fmtHM(d);
  if (yesterday) return '昨天 ' + fmtHM(d);
  return d.toLocaleDateString('zh-CN', { month: 'numeric', day: 'numeric' }) + ' ' + fmtHM(d);
};
const fmtUptime = (ms) => {
  const s = Math.max(0, Math.floor(ms / 1000));
  if (s < 60) return s + ' 秒';
  const m = Math.floor(s / 60);
  if (m < 60) return m + ' 分 ' + (s % 60) + ' 秒';
  return Math.floor(m / 60) + ' 小时 ' + (m % 60) + ' 分';
};

const state = {
  view: 'overview',
  data: null,
  initialized: false,
  connected: true,
  connectNotified: false,
  polling: false,
  exited: false,
  switching: false,
  updateStarting: false,
  autoStartBusy: false,
  logs: [],
  logTotal: 0,
  logFilter: 'all',
  logQuery: '',
  logSig: '',
  logSeq: 0,
  logKey: '',
  logMaxId: 0,
  logDebounce: null,
  recent: [],
  recentSig: '',
  recentSeq: 0,
  recentMaxId: 0,
  listSig: '',
  listPending: new Set(),
  customDirty: false,
  customSaving: false,
  customValidation: null,
  dismissedNotice: '',
  modalResolver: null,
};

const el = {};

/* ------------------------------ Views ------------------------------ */

function overviewHTML() {
  return `
  <section class="view" id="view-overview" data-view="overview">
    <div class="hero" id="hero">
      <div class="hero-copy">
        <div class="hero-status-row">
          <span class="hero-status"><span class="dot"></span><span id="heroStatusText">读取状态…</span></span>
          <span class="hero-kicker" id="heroKicker">LOCAL FILTER</span>
        </div>
        <h1 id="heroTitle">少一点打扰，<br>多一点专注。</h1>
        <p id="heroDesc">Hush 正在本机过滤广告与追踪请求。网页照常加载，隐私留在你的电脑里。</p>
        <div class="hero-actions">
          <button class="btn primary" id="heroPrimary">查看请求日志 ${icon('arrowUpRight', 15)}</button>
          <button class="btn subtle" id="heroSecondary">暂停保护 ${icon('pause', 14)}</button>
        </div>
      </div>
      <div class="hero-card">
        <div class="hero-chip"><span class="dot"></span><span id="heroChip">正在连接</span></div>
        <div class="hero-big-label"><span>今日已拦截</span><span class="mono" id="heroDate"></span></div>
        <div class="hero-big-number" id="heroBig">0</div>
        <div class="hero-big-unit">次广告与追踪请求</div>
        <div class="hero-card-rule"></div>
        <div class="hero-rate-row"><span>拦截率</span><strong id="heroRate">0%</strong><span id="heroRateSub">今日共 0 次请求</span></div>
        <div class="hero-mini-grid">
          <div class="hero-mini"><div class="hero-mini-label">本次会话</div><div class="hero-mini-value" id="heroSession">0 次拦截</div></div>
          <div class="hero-mini"><div class="hero-mini-label">过滤位置</div><div class="hero-mini-value">本机回环</div></div>
        </div>
      </div>
    </div>

    <div class="metrics">
      <div class="metric">
        <div class="metric-top"><span class="metric-label">今日请求</span><span class="metric-icon">${icon('activity', 15)}</span></div>
        <div class="metric-value" id="metricTodayTotal">0</div>
        <div class="metric-sub">HTTP 与 HTTPS 请求</div>
      </div>
      <div class="metric">
        <div class="metric-top"><span class="metric-label">本次会话拦截</span><span class="metric-icon mint">${icon('shield', 15)}</span></div>
        <div class="metric-value" id="metricSession">0</div>
        <div class="metric-sub" id="metricSessionSub">自本次启动以来</div>
      </div>
      <div class="metric">
        <div class="metric-top"><span class="metric-label">生效规则</span><span class="metric-icon lav">${icon('layers', 15)}</span></div>
        <div class="metric-value" id="metricRules">0</div>
        <div class="metric-sub" id="metricRulesSub">0 个列表生效</div>
      </div>
      <div class="metric">
        <div class="metric-top"><span class="metric-label">本次运行</span><span class="metric-icon peach">${icon('clock', 15)}</span></div>
        <div class="metric-value" id="metricUptime">0 秒</div>
        <div class="metric-sub">轻量单进程 · 无 Electron</div>
      </div>
    </div>

    <div class="dash-grid">
      <div class="panel chart-panel">
        <div class="card-head">
          <div><h2 class="card-title">拦截活动</h2><div class="card-sub">最近 30 分钟 · 每分钟请求</div></div>
          <div class="chart-legend">
            <span class="legend-item"><span class="legend-dot"></span>拦截</span>
            <span class="legend-item"><span class="legend-dot allowed"></span>放行</span>
          </div>
        </div>
        <div class="chart-body">
          <div class="chart-bars" id="chartBars"></div>
          <div class="chart-axis"><span id="chartAxisStart"></span><span id="chartAxisMid"></span><span>现在</span></div>
          <div class="chart-empty" id="chartEmpty" hidden>
            ${icon('activity', 24)}
            <strong>还没有流量经过 Hush</strong>
            <span>开启保护后浏览几个网页，这里就会出现实时的请求活动。</span>
          </div>
        </div>
      </div>

      <div class="panel recent-panel">
        <div class="card-head">
          <div><h2 class="card-title">最近拦截</h2><div class="card-sub">最新命中的规则</div></div>
          <button class="link-btn" data-goto="logs">全部日志 ${icon('arrowUpRight', 13)}</button>
        </div>
        <div class="recent-list" id="recentList"></div>
      </div>
    </div>

    <div class="bottom-grid">
      <div class="panel flow-panel">
        <div class="card-head">
          <div><h2 class="card-title">请求的去向</h2><div class="card-sub">透明转发，只拦截命中规则的域名</div></div>
        </div>
        <div class="flow">
          <span class="flow-node">${icon('monitor', 14)} 浏览器</span>
          <span class="flow-arrow">${icon('arrowRight', 14)}</span>
          <span class="flow-node ink" id="flowProxy">${icon('shield', 14)} Hush 127.0.0.1</span>
          <span class="flow-arrow">${icon('arrowRight', 14)}</span>
          <span class="flow-node">${icon('globe', 14)} 互联网</span>
        </div>
        <p class="flow-note">系统代理把流量交给本机 Hush。命中规则时直接返回拦截响应，其余请求原样转发；HTTPS 只检查 CONNECT 域名，不安装证书，也不读取页面内容。</p>
      </div>
      <div class="panel coverage-panel">
        <div class="card-head">
          <div><h2 class="card-title">当前规则</h2><div class="card-sub" id="coverageSub">启用的列表</div></div>
          <button class="link-btn" data-goto="filters">管理 ${icon('arrowUpRight', 13)}</button>
        </div>
        <div class="coverage-list" id="coverageList"></div>
      </div>
    </div>

    <div class="dash-foot"><span>所有判断都在本机完成</span><span>·</span><span>不收集、不上传浏览记录</span></div>
  </section>`;
}

function logsHTML() {
  return `
  <section class="view" id="view-logs" data-view="logs">
    <div class="page-head">
      <div>
        <div class="eyebrow">REQUESTS</div>
        <h1>请求日志</h1>
        <p>实时查看经过 Hush 的每一次请求。日志只保存在内存中，重启后自动清空。</p>
      </div>
      <div class="page-actions">
        <button class="btn ghost sm" id="clearLogsBtn">${icon('trash', 14)} 清空日志</button>
      </div>
    </div>

    <div class="panel toolbar">
      <div class="segmented" id="logFilterSeg">
        <button class="seg-btn active" data-filter="all">全部 <span class="seg-count" id="segAll">0</span></button>
        <button class="seg-btn" data-filter="blocked">已拦截</button>
        <button class="seg-btn" data-filter="allowed">已放行</button>
        <button class="seg-btn" data-filter="error">失败</button>
      </div>
      <div class="search-box">
        ${icon('search', 15)}
        <input id="logSearch" type="text" placeholder="搜索域名、规则或来源…" autocomplete="off" spellcheck="false" aria-label="搜索请求日志">
        <button class="search-clear" id="logSearchClear" aria-label="清空搜索" hidden>${icon('x', 13)}</button>
      </div>
      <div class="toolbar-spacer"></div>
      <div class="toolbar-count" id="logToolbarCount">最近 0 条</div>
    </div>

    <div class="panel table-panel">
      <div class="table-scroll">
        <table class="log-table">
          <colgroup><col style="width:88px"><col><col style="width:118px"><col style="width:172px"><col style="width:96px"></colgroup>
          <thead><tr><th>状态</th><th>请求</th><th>协议</th><th>规则来源</th><th>时间</th></tr></thead>
          <tbody id="logTbody"></tbody>
        </table>
      </div>
      <div class="table-foot"><span>最多保留最近 1,500 条请求</span><span>仅存于内存 · 不写入磁盘</span></div>
    </div>
  </section>`;
}

function filtersHTML() {
  return `
  <section class="view" id="view-filters" data-view="filters">
    <div class="page-head">
      <div>
        <div class="eyebrow">FILTERS</div>
        <h1>过滤规则</h1>
        <p>组合社区维护的域名清单，或写下自己的规则。所有列表都会在本机解析，启用后立即生效。</p>
      </div>
      <div class="page-actions">
        <button class="btn primary" id="updateAllBtn">${icon('refresh', 15)} <span id="updateAllLabel">检查更新</span></button>
      </div>
    </div>

    <div class="update-banner" id="updateBanner">
      <span class="banner-icon" id="updateBannerIcon">${icon('refresh', 15)}</span>
      <span class="banner-text" id="updateBannerText">规则会在首次启动时自动获取，之后每天检查一次。</span>
      <span class="banner-time" id="updateBannerTime"></span>
    </div>

    <div class="rule-list" id="ruleList"></div>

    <div class="panel custom-panel">
      <div class="panel-head">
        <div>
          <div class="eyebrow">CUSTOM RULES</div>
          <h2>自定义规则</h2>
          <p>每行一条。域名规则会同时匹配自身和所有子域名；白名单优先于屏蔽规则。</p>
        </div>
        <span class="badge lav" id="customBadge">0 条生效</span>
      </div>
      <div class="syntax-row">
        <code>example.com</code><span>屏蔽域名</span>
        <code>||ads.example.com^</code><span>Adblock 写法</span>
        <code>@@||example.com^</code><span>加入白名单</span>
        <code>! 注释</code>
      </div>
      <textarea class="rule-editor" id="customRules" maxlength="131072" spellcheck="false" autocomplete="off" aria-label="自定义规则" placeholder="example.com&#10;||tracker.example.org^&#10;@@||cdn.example.com^"></textarea>
      <div class="custom-foot">
        <span class="custom-hint" id="customHint">仅支持域名级规则；元素隐藏、路径、正则和 $ 修饰符不会生效。</span>
        <button class="btn primary sm" id="customSaveBtn" disabled>保存并应用</button>
      </div>
      <div class="custom-errors" id="customErrors" hidden></div>
    </div>
  </section>`;
}

function settingsHTML() {
  return `
  <section class="view" id="view-settings" data-view="settings">
    <div class="page-head">
      <div>
        <div class="eyebrow">SETTINGS</div>
        <h1>设置</h1>
        <p>启动方式、系统代理接管与本地数据。所有设置只影响这台电脑上的当前用户。</p>
      </div>
    </div>

    <div class="settings-stack">
      <div class="panel setting-panel">
        <div class="setting-panel-title">启动</div>
        <div class="setting-row">
          <div class="setting-info">
            <div class="setting-name">开机自动启动</div>
            <div class="setting-desc">登录 Windows 后在托盘中静默启动并自动开启保护。会在当前用户启动项中写入 Hush 的路径，可随时关闭。</div>
          </div>
          <div class="setting-control">
            <button class="switch" id="autoStartSwitch" role="switch" aria-checked="false" aria-label="开机自动启动"><span class="switch-track"><span class="switch-knob"></span></span></button>
          </div>
        </div>
        <div class="setting-row">
          <div class="setting-info">
            <div class="setting-name">应用窗口</div>
            <div class="setting-desc">在独立窗口中重新打开 Hush。关闭窗口不会停止保护，可以随时从任务栏托盘再次打开。</div>
          </div>
          <div class="setting-control">
            <button class="btn ghost sm" id="openWindowBtn">${icon('external', 14)} 打开窗口</button>
          </div>
        </div>
      </div>

      <div class="panel setting-panel">
        <div class="setting-panel-title">网络接管</div>
        <div class="kv-grid">
          <div class="kv"><div class="kv-label">本地过滤代理</div><div class="kv-value" id="kvProxy">—</div></div>
          <div class="kv"><div class="kv-label">界面地址</div><div class="kv-value" id="kvApi">—</div></div>
          <div class="kv"><div class="kv-label">接管状态</div><div class="kv-value" id="kvOwned">—</div></div>
          <div class="kv"><div class="kv-label">上游链路</div><div class="kv-value" id="kvUpstream">—</div></div>
        </div>
        <div class="proxy-note">
          ${icon('info', 15)}
          <span>Hush 只接管当前用户的 Windows 系统代理，不需要管理员权限，也不修改 hosts 文件。暂停保护或退出时，会自动恢复进入前的代理设置（包括原有的 PAC 与上游代理）。</span>
        </div>
        <div class="setting-row">
          <div class="setting-info">
            <div class="setting-name">系统代理开关</div>
            <div class="setting-desc" id="proxySwitchDesc">保护开启时，浏览器与遵循系统代理的应用都会经过 Hush。</div>
          </div>
          <div class="setting-control">
            <button class="btn ghost sm" id="pauseProtectBtn">暂停保护</button>
          </div>
        </div>
      </div>

      <div class="panel setting-panel">
        <div class="setting-panel-title">本地数据</div>
        <div class="setting-row">
          <div class="setting-info">
            <div class="setting-name">数据目录</div>
            <div class="setting-desc"><code id="dataDirText">—</code><br>配置、规则缓存和统计都保存在这里；删除此目录即可清空全部本地数据。</div>
          </div>
          <div class="setting-control">
            <button class="btn ghost sm" id="openDataBtn">${icon('folder', 14)} 打开文件夹</button>
          </div>
        </div>
        <div class="setting-row">
          <div class="setting-info">
            <div class="setting-name">请求日志</div>
            <div class="setting-desc">日志仅保存在内存中，最多保留最近 1,500 条。清空日志不会重置拦截统计。</div>
          </div>
          <div class="setting-control">
            <button class="btn ghost sm" id="clearLogsSettingsBtn">${icon('trash', 14)} 清空日志</button>
          </div>
        </div>
      </div>

      <div class="panel setting-panel">
        <div class="setting-panel-title">关于</div>
        <div class="about-hero">
          <div class="brand-mark" aria-hidden="true"><svg viewBox="0 0 256 256"><rect x="9" y="9" width="238" height="238" rx="58" fill="#141413"/><rect x="70" y="113" width="116" height="30" rx="15" fill="#fff"/></svg></div>
          <div>
            <div class="about-title">Hush <span id="aboutVersion" class="mono" style="font-family:var(--font-mono);font-size:11px;font-weight:500;color:var(--faint);letter-spacing:0">v1.0.0</span></div>
            <div class="about-tag">A quieter internet · portable local ad filter</div>
          </div>
        </div>
        <div class="fact-grid">
          <div class="fact"><div class="fact-label">可执行文件</div><div class="fact-value" id="factExe">—</div></div>
          <div class="fact"><div class="fact-label">当前堆内存</div><div class="fact-value" id="factMem">—</div></div>
          <div class="fact"><div class="fact-label">运行时</div><div class="fact-value" id="factRuntime">—</div></div>
        </div>
        <p class="about-copy">Hush 是一个本地 HTTP 代理式广告拦截器：系统代理把流量交给本机代理，命中规则时直接拦截，其余请求原样转发。HTTPS 只依据 CONNECT 域名过滤，不安装根证书，也不读取页面内容。<br><br>设计参考了 Zen、AdGuard Home 与 uBlock Origin 的公开思路；界面采用克制的暖白纸感、细描边与柔和渐变，向 Codex 官网的视觉语言致意。</p>
        <div class="setting-row danger-row">
          <div class="setting-info">
            <div class="setting-name">退出 Hush</div>
            <div class="setting-desc">停止过滤、恢复系统代理并结束进程。下次启动时会按当前设置重新开启保护。</div>
          </div>
          <div class="setting-control">
            <button class="btn danger sm" id="exitBtn">${icon('power', 14)} 退出并恢复系统代理</button>
          </div>
        </div>
      </div>
    </div>
  </section>`;
}

/* ------------------------------ API ------------------------------ */

async function api(path, opts = {}) {
  const headers = { 'X-Hush-Token': TOKEN };
  const init = { method: opts.method || 'GET', headers, cache: 'no-store' };
  if (opts.body !== undefined) {
    headers['Content-Type'] = 'application/json';
    init.body = JSON.stringify(opts.body);
  }
  let res;
  try {
    res = await fetch(path, init);
  } catch (_) {
    throw new Error('无法连接到 Hush 本地服务');
  }
  let data = null;
  try { data = await res.json(); } catch (_) { /* empty */ }
  if (!res.ok) throw new Error((data && data.error) || `请求失败（${res.status}）`);
  return data;
}

/* ------------------------------ Toast / modal ------------------------------ */

function toast(message, type = 'info') {
  const stack = el.toastStack;
  if (!stack) return;
  const node = document.createElement('div');
  node.className = `toast ${type}`;
  const ic = type === 'ok' ? icon('checkCircle', 15) : type === 'err' ? icon('alertCircle', 15) : icon('info', 15);
  node.innerHTML = `${ic}<span>${esc(message)}</span>`;
  stack.appendChild(node);
  while (stack.children.length > 3) stack.firstElementChild.remove();
  setTimeout(() => {
    node.classList.add('out');
    setTimeout(() => node.remove(), 220);
  }, 3400);
}

function confirmDialog({ title, text, confirmLabel = '确认', cancelLabel = '取消', danger = false, iconName = 'alert' }) {
  return new Promise(resolve => {
    state.modalResolver = resolve;
    el.modalTitle.textContent = title;
    el.modalText.textContent = text;
    el.modalConfirm.textContent = confirmLabel;
    el.modalCancel.textContent = cancelLabel;
    el.modalConfirm.className = 'btn primary';
    el.modalIcon.classList.toggle('danger', !!danger);
    el.modalIcon.innerHTML = icon(iconName, 20);
    el.modal.hidden = false;
    setTimeout(() => el.modalConfirm.focus(), 30);
  });
}

function closeModal(result) {
  if (!state.modalResolver) return;
  const resolve = state.modalResolver;
  state.modalResolver = null;
  el.modal.hidden = true;
  resolve(result);
}

/* ------------------------------ Renderers ------------------------------ */

function renderShell() {
  const s = state.data;
  if (!s) return;
  const p = s.protection;
  el.sideVersion.textContent = 'v' + s.app.version;
  el.aboutVersion.textContent = 'v' + s.app.version;
  el.sideTitle.textContent = p.enabled ? '保护已开启' : '保护已暂停';
  el.sideMeta.textContent = p.enabled
    ? (p.system_owned ? '系统代理已接管' : p.safe_mode ? '安全模式 · 仅本地端口' : '等待接管系统代理')
    : '系统代理已恢复';
  el.sideStatus.classList.toggle('is-off', !p.enabled);
  el.sideProxyAddr.textContent = p.proxy_addr;

  el.masterSwitch.setAttribute('aria-checked', p.enabled ? 'true' : 'false');
  el.masterLabel.textContent = p.enabled ? '保护中' : '已暂停';
  el.masterSwitch.disabled = state.switching;

  el.proxyPill.classList.remove('on', 'off', 'warn');
  let pill = '系统代理 · 已恢复';
  if (!p.enabled) { pill = '已暂停 · 系统代理已恢复'; el.proxyPill.classList.add('off'); }
  else if (p.safe_mode) { pill = '安全模式 · 本地过滤'; el.proxyPill.classList.add('on'); }
  else if (p.system_owned) { pill = '系统代理 · 已接管'; el.proxyPill.classList.add('on'); }
  else { pill = '系统代理 · 接管中'; el.proxyPill.classList.add('warn'); }
  el.proxyPillText.textContent = pill;
  el.proxyPill.title = p.upstream ? `上游代理：${p.upstream}` : '';

  const count = s.logs_count || 0;
  el.navLogsCount.hidden = count === 0;
  el.navLogsCount.textContent = count > 999 ? '999+' : String(count);

  let notice = '';
  if (!state.connected) notice = '无法连接到 Hush 本地服务。请从系统托盘重新打开 Hush 窗口。';
  else if (p.notice) notice = p.notice;
  if (notice && notice !== state.dismissedNotice) {
    el.noticeBar.hidden = false;
    el.noticeText.textContent = notice;
  } else {
    el.noticeBar.hidden = true;
  }
}

function renderHero() {
  const s = state.data;
  if (!s) return;
  const p = s.protection, st = s.stats;
  el.hero.classList.toggle('is-off', !p.enabled);
  el.heroStatusText.textContent = p.enabled ? '保护已开启' : '保护已暂停';
  el.heroKicker.textContent = p.enabled
    ? (p.system_owned ? 'SYSTEM PROXY · ACTIVE' : p.safe_mode ? 'SAFE MODE · LOCAL ONLY' : 'LOCAL FILTER · ACTIVE')
    : 'PROTECTION PAUSED';
  el.heroTitle.innerHTML = p.enabled ? '少一点打扰，<br>多一点专注。' : '广告拦截已暂停。';
  el.heroDesc.textContent = p.enabled
    ? 'Hush 正在本机过滤广告与追踪请求。网页照常加载，隐私留在你的电脑里。'
    : '系统代理已经恢复，Hush 仍在托盘中待命。点击开关即可继续过滤。';
  el.heroPrimary.innerHTML = p.enabled
    ? `查看请求日志 ${icon('arrowUpRight', 15)}`
    : `开启保护 ${icon('play', 14)}`;
  el.heroSecondary.innerHTML = p.enabled
    ? `暂停保护 ${icon('pause', 14)}`
    : `管理规则 ${icon('layers', 14)}`;
  el.heroSecondary.dataset.action = p.enabled ? 'pause' : 'rules';
  el.heroPrimary.disabled = state.switching;
  el.heroSecondary.disabled = state.switching;
  el.heroChip.textContent = p.safe_mode
    ? '安全模式'
    : p.enabled && p.system_owned ? '系统代理已接管' : p.enabled ? '本地过滤中' : '系统代理已恢复';
  el.heroDate.textContent = new Date().toLocaleDateString('zh-CN', { month: 'numeric', day: 'numeric' });
  el.heroBig.textContent = num(st.today_blocked);
  el.heroRate.textContent = pct(st.today_blocked, st.today_total);
  el.heroRateSub.textContent = `今日共 ${num(st.today_total)} 次请求`;
  el.heroSession.textContent = `${num(st.session_blocked)} 次拦截`;
  if (p.proxy_addr) el.flowProxy.innerHTML = `${icon('shield', 14)} Hush ${esc(p.proxy_addr.replace('127.0.0.1', '127.0.0.1'))}`;
}

function renderMetrics() {
  const s = state.data;
  if (!s) return;
  const st = s.stats;
  el.metricTodayTotal.textContent = num(st.today_total);
  el.metricSession.textContent = num(st.session_blocked);
  el.metricRules.textContent = num(st.rule_count);
  el.metricRulesSub.textContent = `${num(st.list_count)} 个列表生效 · ${num(st.allow_count)} 条白名单`;
  updateUptime();
}

function updateUptime() {
  if (!state.data) return;
  const started = new Date(state.data.app.started_at).getTime();
  if (!isNaN(started)) el.metricUptime.textContent = fmtUptime(Date.now() - started);
}

function renderChart() {
  const s = state.data;
  if (!s) return;
  const tl = Array.isArray(s.timeline) ? s.timeline : [];
  if (!tl.length) {
    el.chartBars.innerHTML = '';
    el.chartEmpty.hidden = false;
    return;
  }
  let max = 1;
  let sum = 0;
  tl.forEach(b => { if (b.total > max) max = b.total; sum += b.total || 0; });
  el.chartEmpty.hidden = sum > 0;
  el.chartBars.innerHTML = tl.map(b => {
    const blocked = Number(b.blocked) || 0;
    const allowed = Math.max(0, (Number(b.total) || 0) - blocked);
    const label = fmtHM(Number(b.minute) * 60000);
    const bp = blocked ? Math.max(3, (blocked / max) * 100).toFixed(1) : 0;
    const ap = allowed ? Math.max(3, (allowed / max) * 100).toFixed(1) : 0;
    return `<div class="bar-col${b.total ? '' : ' is-empty'}" title="${esc(label)} · 拦截 ${blocked} · 放行 ${allowed}"><div class="bar-stack">${blocked ? `<div class="bar-blocked" style="height:${bp}%"></div>` : ''}${allowed ? `<div class="bar-allowed" style="height:${ap}%"></div>` : ''}</div></div>`;
  }).join('');
  el.chartAxisStart.textContent = fmtHM(Number(tl[0].minute) * 60000);
  el.chartAxisMid.textContent = fmtHM(Number(tl[Math.floor(tl.length / 2)].minute) * 60000);
}

function renderCoverage() {
  const s = state.data;
  if (!s) return;
  const enabled = s.lists.filter(l => l.enabled);
  el.coverageSub.textContent = `${enabled.length} 个列表 · ${num(s.stats.rule_count)} 条域名规则`;
  el.coverageList.innerHTML = enabled.map(l => `
    <div class="coverage-row">
      <span class="coverage-dot"></span>
      <span class="coverage-name">${esc(l.name)}</span>
      <span class="coverage-num">${l.rule_count ? num(l.rule_count) : '待更新'}</span>
    </div>`).join('');
}

function favClass(host) {
  let h = 0;
  for (let i = 0; i < host.length; i++) h = (h * 31 + host.charCodeAt(i)) >>> 0;
  return ['c1', 'c2', 'c3', 'c4', 'c5'][h % 5];
}

function renderRecent(force = false) {
  const tick = Math.floor(Date.now() / 15000);
  const sig = state.recent.map(e => e.id).join(',') + '|' + tick;
  if (!force && sig === state.recentSig) return;
  state.recentSig = sig;
  if (!state.recent.length) {
    el.recentList.innerHTML = `
      <div class="empty">
        <div class="empty-art">${icon('shield', 24)}</div>
        <strong>这里还很安静</strong>
        <span>被 Hush 拦截的广告与追踪请求会实时出现在这里。</span>
      </div>`;
    return;
  }
  el.recentList.innerHTML = state.recent.slice(0, 6).map(e => {
    const host = String(e.host || '未知域名');
    const clean = host.replace(/^www\./, '');
    const letter = clean.charAt(0).toUpperCase() || '?';
    const source = e.source || '规则拦截';
    const meta = `${source}${e.scheme ? ' · ' + String(e.scheme).toUpperCase() : ''}`;
    return `<div class="recent-row" title="${esc(e.url || host)}">
      <div class="fav ${favClass(host)}">${esc(letter)}</div>
      <div class="recent-main">
        <div class="recent-host">${esc(host)}</div>
        <div class="recent-meta">${esc(meta)}</div>
      </div>
      <div class="recent-time" title="${esc(fmtFull(e.time))}">${esc(fmtRelative(e.time))}</div>
    </div>`;
  }).join('');
}

function logRowHTML(e) {
  const status = e.status || 'allowed';
  const label = status === 'blocked' ? '已拦截' : status === 'error' ? '连接失败' : '已放行';
  const host = e.host || '未知域名';
  const scheme = String(e.scheme || 'http').toUpperCase();
  let sub = '';
  if (status === 'error') {
    sub = `${e.method || ''} ${scheme} · 连接失败`;
  } else if (e.method === 'CONNECT') {
    sub = `CONNECT · TLS 隧道（未解密）`;
  } else {
    let path = e.url || '';
    if (path.startsWith('http://') || path.startsWith('https://')) {
      const idx = path.indexOf('/', path.indexOf('//') + 2);
      path = idx >= 0 ? path.slice(idx) : '/';
    }
    sub = `${e.method || 'GET'} ${scheme} · ${path || '/'}`;
  }
  let source;
  if (status === 'blocked') {
    source = `<span class="source-tag">${esc(e.source || '规则拦截')}</span><span class="rule-text">${esc(e.rule || '')}</span>`;
  } else if (status === 'error') {
    source = `<span class="source-tag">${esc(e.source || '上游连接失败')}</span><span class="rule-text">${esc(host)}</span>`;
  } else {
    source = `<span class="source-tag" style="color:var(--faint)">放行</span>`;
  }
  return `<tr>
    <td><span class="status-chip ${esc(status)}"><span class="chip-dot"></span>${label}</span></td>
    <td><div class="req-cell"><div class="req-host" title="${esc(host)}">${esc(host)}</div><div class="req-sub" title="${esc(e.url || '')}">${esc(sub)}</div></div></td>
    <td><div class="proto-cell"><b>${esc(scheme)}</b> · ${esc(e.method || '')}</div></td>
    <td><div class="source-cell">${source}</div></td>
    <td><div class="time-cell" title="${esc(fmtFull(e.time))}">${esc(fmtRelative(e.time))}</div></td>
  </tr>`;
}

function renderLogs(force = false) {
  const tick = Math.floor(Date.now() / 15000);
  const sig = state.logFilter + '|' + state.logQuery + '|' + state.logTotal + '|' + state.logs.map(e => e.id).join(',') + '|' + tick;
  if (!force && sig === state.logSig) return;
  state.logSig = sig;
  el.segAll.textContent = num(state.logTotal);
  const shown = state.logs.length;
  el.logToolbarCount.textContent = state.logQuery.trim()
    ? `找到 ${num(shown)} 条 · 共 ${num(state.logTotal)} 条`
    : `显示最近 ${num(shown)} 条 · 共 ${num(state.logTotal)} 条`;
  $$('.seg-btn', el.logFilterSeg).forEach(b => b.classList.toggle('active', b.dataset.filter === state.logFilter));
  if (!shown) {
    let title = '还没有请求经过 Hush';
    let desc = '开启保护并浏览网页后，拦截与放行的请求会实时出现在这里。';
    if (state.logQuery.trim()) {
      title = '没有匹配的请求';
      desc = '换一个域名或规则关键词试试。';
    } else if (state.logFilter === 'blocked') {
      title = '还没有被拦截的请求'; desc = '当网页尝试加载广告或追踪域名时，会出现在这里。';
    } else if (state.logFilter === 'allowed') {
      title = '还没有放行的请求'; desc = '没有命中规则的请求会显示为已放行。';
    } else if (state.logFilter === 'error') {
      title = '没有失败的请求'; desc = '上游连接失败时才会记录在这里。';
    }
    el.logTbody.innerHTML = `<tr><td colspan="5"><div class="table-empty"><div class="empty-art">${icon('search', 22)}</div><strong>${esc(title)}</strong><span class="muted" style="font-size:11px;margin-top:4px">${esc(desc)}</span></div></td></tr>`;
    return;
  }
  el.logTbody.innerHTML = state.logs.map(logRowHTML).join('');
}

function listBadge(l, index) {
  if (l.built_in) return '<span class="badge dark">内置</span>';
  if (l.id === 'adguard-base') return '<span class="badge lav">主要</span>';
  if (l.id === 'adguard-china') return '<span class="badge">中文</span>';
  if (l.id === 'easyprivacy') return '<span class="badge">隐私</span>';
  if (l.id === 'peter-lowe') return '<span class="badge">轻量</span>';
  if (l.id === 'adguard-spyware') return '<span class="badge">进阶 · 大体积</span>';
  return '';
}

function renderFilters() {
  const s = state.data;
  if (!s) return;
  const lists = s.lists || [];
  const updating = Array.isArray(s.update.updating) ? s.update.updating : [];
  const pendingArr = Array.from(state.listPending).sort();

  // Update banner + check button
  const updateAllLabel = el.updateAllLabel;
  if (updating.length) {
    const names = updating.map(id => { const l = lists.find(x => x.id === id); return l ? l.name : id; });
    el.updateBanner.classList.add('is-busy');
    el.updateBannerIcon.innerHTML = icon('refresh', 15, 'spin');
    el.updateBannerText.innerHTML = `<strong>正在更新</strong> ${esc(names.join('、'))}…`;
    el.updateBannerTime.textContent = '';
    updateAllLabel.textContent = '更新中…';
    el.updateAllBtn.disabled = true;
  } else {
    el.updateBanner.classList.remove('is-busy');
    el.updateBannerIcon.innerHTML = s.update.summary ? icon('checkCircle', 15) : icon('refresh', 15);
    el.updateBannerText.innerHTML = s.update.summary ? esc(s.update.summary) : '规则会在首次启动时自动获取，之后每天检查一次。';
    el.updateBannerTime.textContent = s.update.at ? fmtDay(s.update.at) : '';
    updateAllLabel.textContent = state.updateStarting ? '正在检查…' : '检查更新';
    el.updateAllBtn.disabled = state.updateStarting || updating.length > 0;
  }

  // Rule cards
  const sig = JSON.stringify({
    l: lists.map(l => [l.id, l.enabled, l.rule_count, l.allow_count, l.skipped, l.updated_at, l.error, l.updating]),
    p: pendingArr,
  });
  if (sig !== state.listSig) {
    state.listSig = sig;
    el.ruleList.innerHTML = lists.map((l, i) => {
      const pending = state.listPending.has(l.id);
      const cls = ['rule-card'];
      if (!l.enabled) cls.push('disabled');
      let meta = '';
      if (l.rule_count > 0) {
        meta += `<span class="count">${num(l.rule_count)} 条域名规则</span>`;
        if (l.allow_count > 0) meta += `<span class="dot-sep"></span><span>${num(l.allow_count)} 条白名单</span>`;
        if (l.skipped > 0) meta += `<span class="dot-sep"></span><span>忽略 ${num(l.skipped)} 行非域名规则</span>`;
        if (l.built_in) {
          meta += `<span class="dot-sep"></span><span>随应用内置 · 离线可用</span>`;
        } else {
          meta += `<span class="dot-sep"></span><span>更新于 ${esc(fmtDay(l.updated_at))}</span>`;
        }
      } else if (l.built_in) {
        meta += `<span class="count">0 条域名规则</span><span class="dot-sep"></span><span>随应用内置 · 离线可用</span>`;
      } else if (l.updating) {
        meta += `<span>正在下载并解析规则…</span>`;
      } else {
        meta += `<span>尚未下载 · 启用后会自动获取</span>`;
      }
      if (l.license && !l.built_in) meta += `<span class="dot-sep"></span><span>${esc(l.license)}</span>`;
      const loading = (l.updating || pending) && !l.built_in
        ? `<div class="rule-loading">${icon('refresh', 13, 'spin')} ${l.updating ? (l.rule_count ? '正在检查更新…' : '正在获取列表…') : '正在应用…'}</div>`
        : '';
      const err = l.error ? `<div class="rule-error">${esc(l.error)}</div>` : '';
      const disabled = l.built_in || pending;
      const switchCls = 'switch rule-switch' + (l.built_in ? ' is-locked' : '');
      return `<div class="${cls.join(' ')}">
        <div class="rule-index">${String(i + 1).padStart(2, '0')}</div>
        <div class="rule-main">
          <div class="rule-head">
            <h3 class="rule-name">${esc(l.name)}</h3>
            ${listBadge(l, i)}
            ${l.built_in ? '' : (l.enabled ? '<span class="badge green">已启用</span>' : '<span class="badge">已停用</span>')}
          </div>
          <p class="rule-desc">${esc(l.description)}</p>
          <div class="rule-meta">${meta}</div>
          ${loading}${err}
        </div>
        <button class="${switchCls}" role="switch" aria-checked="${l.enabled ? 'true' : 'false'}" aria-label="${l.enabled ? '停用' : '启用'} ${esc(l.name)}" data-list-toggle="${esc(l.id)}" ${disabled ? 'disabled' : ''}>
          <span class="switch-track"><span class="switch-knob"></span></span>
        </button>
      </div>`;
    }).join('');
  }

  // Custom rules
  const c = s.custom;
  if (state.customDirty) {
    el.customBadge.textContent = '有未保存的修改';
    el.customBadge.className = 'badge amber';
  } else if (state.customSaving) {
    el.customBadge.textContent = '正在应用…';
    el.customBadge.className = 'badge';
  } else {
    el.customBadge.textContent = `${num(c.blocks + c.allows)} 条生效`;
    el.customBadge.className = 'badge lav';
  }
  if (!state.customDirty) {
    el.customHint.textContent = `生效：${num(c.blocks)} 条屏蔽 · ${num(c.allows)} 条白名单` +
      (c.ignored ? ` · 忽略 ${num(c.ignored)} 行注释/空行` : '') +
      (state.customValidation && state.customValidation.errors && state.customValidation.errors.length
        ? ` · ${state.customValidation.errors.length} 行未采用` : '');
  }
  el.customSaveBtn.disabled = !state.customDirty || state.customSaving;
  el.customSaveBtn.textContent = state.customSaving ? '正在应用…' : '保存并应用';
  if (!state.customDirty && document.activeElement !== el.customRules) {
    if (el.customRules.value !== c.rules) el.customRules.value = c.rules;
  }
  renderCustomValidation();
}

function renderCustomValidation() {
  const v = state.customValidation;
  if (!v || !v.errors || !v.errors.length) {
    el.customErrors.hidden = true;
    return;
  }
  el.customErrors.hidden = false;
  el.customErrors.innerHTML = `<strong>以下 ${v.errors.length} 行未采用（其余有效规则已生效）</strong><ul>${v.errors.map(e => `<li>${esc(e)}</li>`).join('')}</ul>`;
}

function renderSettings() {
  const s = state.data;
  if (!s) return;
  const p = s.protection, a = s.app;
  el.kvProxy.textContent = p.proxy_addr;
  el.kvApi.textContent = 'http://' + p.api_addr;
  el.kvOwned.textContent = p.safe_mode ? '安全模式（未接管）' : p.system_owned ? '已接管' : (p.enabled ? '接管中' : '未接管');
  el.kvOwned.classList.toggle('green', !!p.system_owned);
  el.kvUpstream.textContent = p.upstream ? `${p.upstream} · 已串联` : '直连';
  el.dataDirText.textContent = a.data_dir;
  el.pauseProtectBtn.textContent = p.enabled ? '暂停保护' : '开启保护';
  el.pauseProtectBtn.disabled = state.switching;
  el.proxySwitchDesc.textContent = p.enabled
    ? '保护开启时，浏览器与遵循系统代理的应用都会经过 Hush。点击可暂停并立即恢复原代理设置。'
    : '当前未接管系统代理，流量不经过 Hush。点击可重新接管并开启过滤。';
  el.autoStartSwitch.setAttribute('aria-checked', s.auto_start ? 'true' : 'false');
  el.autoStartSwitch.disabled = state.autoStartBusy;

  el.factExe.innerHTML = `${(Number(a.exe_size_mb) || 0).toFixed(1)}<small>MB</small>`;
  el.factMem.innerHTML = `${(Number(a.memory_mb) || 0).toFixed(1)}<small>MB</small>`;
  const goVer = String(a.go_version || '').replace(/^go/, '');
  el.factRuntime.innerHTML = `${esc(goVer)}<small>Go</small>`;
  el.factRuntime.title = `${a.go_version || ''} · Go 标准库，零第三方依赖`;
}

function renderAll() {
  if (!state.data) return;
  renderShell();
  renderHero();
  renderMetrics();
  renderChart();
  renderCoverage();
  renderFilters();
  renderSettings();
  renderRecent();
}

function applyState(s) {
  const prev = state.data;
  const prevUpd = prev && prev.update && Array.isArray(prev.update.updating) ? prev.update.updating.length : 0;
  const newUpd = s.update && Array.isArray(s.update.updating) ? s.update.updating.length : 0;
  state.data = s;
  state.connected = true;
  state.connectNotified = false;
  if (state.initialized && prevUpd > 0 && newUpd === 0 && s.update.summary && s.update.summary !== (prev.update && prev.update.summary || '')) {
    const failed = /失败/.test(s.update.summary);
    toast(failed ? s.update.summary : '规则列表已更新', failed ? 'err' : 'ok');
  }
  state.initialized = true;
  renderAll();
}

/* ------------------------------ Data loading ------------------------------ */

async function refreshState() {
  if (state.exited) return;
  try {
    const s = await api('/api/state');
    applyState(s);
  } catch (e) {
    state.connected = false;
    if (!state.connectNotified && !state.exited) {
      state.connectNotified = true;
      toast(e.message || '无法连接到 Hush 本地服务', 'err');
    }
    if (state.data) renderShell();
    else {
      el.noticeBar.hidden = false;
      el.noticeText.textContent = '无法连接到 Hush 本地服务。请从系统托盘重新打开 Hush 窗口。';
    }
  }
}

async function loadRecent() {
  if (state.exited || !state.data) return;
  const seq = ++state.recentSeq;
  try {
    // Incremental poll: only ask for entries newer than the newest one we hold.
    const res = await api('/api/logs?filter=blocked&limit=6&sinceId=' + state.recentMaxId);
    if (seq !== state.recentSeq) return;
    const before = state.recent.map(e => e.id).join(',');
    if (res.incremental) {
      const seen = new Set(state.recent.map(e => e.id));
      const fresh = (res.entries || []).filter(e => !seen.has(e.id));
      if (fresh.length) state.recent = fresh.concat(state.recent).slice(0, 6);
      const total = Number(res.total) || 0;
      if (total === 0 && state.recent.length) state.recent = [];
      state.recentMaxId = state.recent.length ? state.recent[0].id : state.recentMaxId;
    } else {
      state.recent = res.entries || [];
      state.recentMaxId = state.recent.length ? state.recent[0].id : 0;
    }
    const after = state.recent.map(e => e.id).join(',');
    if (before !== after) state.recentSig = '';
    renderRecent();
  } catch (_) { /* state poll surfaces connection errors */ }
}

async function loadLogs() {
  if (state.exited || !state.data) return;
  const seq = ++state.logSeq;
  const query = state.logQuery.trim();
  const key = state.logFilter + '|' + query;
  const params = new URLSearchParams({ filter: state.logFilter, limit: '200' });
  if (query) params.set('q', query);
  const canInc = state.logKey === key && state.logTotal >= state.logs.length;
  // Incremental poll: fetch only entries with id > newest we already have.
  if (canInc) params.set('sinceId', String(state.logMaxId));
  try {
    const res = await api('/api/logs?' + params.toString());
    if (seq !== state.logSeq) return;
    const total = Number(res.total) || 0;
    if (res.incremental) {
      const fresh = res.entries || [];
      const seen = new Set(state.logs.map(e => e.id));
      const added = fresh.filter(e => !seen.has(e.id));
      if (total < state.logTotal) {
        // Server log store was cleared: rebuild from the fresh entries only.
        state.logs = added.slice(0, 200);
        state.logTotal = total;
        state.logMaxId = state.logs.length ? state.logs[0].id : state.logMaxId;
        state.logKey = key;
      } else if (added.length) {
        state.logs = added.concat(state.logs).slice(0, 200);
        state.logTotal = total;
        state.logMaxId = state.logs[0].id;
      } else {
        state.logTotal = total;
        if (state.logs.length) state.logMaxId = state.logs[0].id;
      }
    } else {
      state.logs = res.entries || [];
      state.logTotal = total;
      state.logKey = key;
      state.logMaxId = state.logs.length ? state.logs[0].id : 0;
    }
    renderLogs();
  } catch (_) { /* state poll surfaces connection errors */ }
}

let pollTimer = null;
async function pollTick() {
  if (state.exited) return;
  if (!document.hidden && !state.polling) {
    state.polling = true;
    try {
      await refreshState();
      if (state.connected) {
        if (state.view === 'overview') await loadRecent();
        else if (state.view === 'logs') await loadLogs();
      }
    } finally {
      state.polling = false;
    }
  }
  if (!state.exited) pollTimer = setTimeout(pollTick, 2000);
}

/* ------------------------------ Actions ------------------------------ */

async function toggleProtection(enabled) {
  if (state.switching || !state.data || state.exited) return;
  state.switching = true;
  renderShell(); renderHero(); renderSettings();
  try {
    const s = await api('/api/protection', { method: 'POST', body: { enabled } });
    applyState(s);
    if (enabled) {
      state.dismissedNotice = '';
      toast(s.protection.system_owned ? '保护已开启，系统代理已接管' : (s.protection.safe_mode ? '保护已开启（安全模式）' : '保护已开启'), 'ok');
    } else {
      toast(s.protection.notice || '保护已暂停，系统代理已恢复', s.protection.notice ? 'err' : 'ok');
    }
    await loadRecent();
  } catch (e) {
    toast(e.message || '切换保护状态失败', 'err');
    await refreshState();
  } finally {
    state.switching = false;
    if (state.data) { renderShell(); renderHero(); renderSettings(); }
  }
}

async function manualUpdate() {
  if (!state.data || state.updateStarting) return;
  const hasExternal = (state.data.lists || []).some(l => l.enabled && !l.built_in);
  if (!hasExternal) { toast('没有已启用的外部规则列表', 'info'); return; }
  state.updateStarting = true;
  renderFilters();
  try {
    const res = await api('/api/lists/update', { method: 'POST', body: { id: 'all' } });
    if (res.state) applyState(res.state);
    if (!res.queued || !res.queued.length) toast('没有可更新的规则列表', 'info');
    else toast(`开始检查 ${res.queued.length} 个规则列表`, 'info');
    await refreshState();
  } catch (e) {
    toast(e.message || '启动更新失败', 'err');
  } finally {
    state.updateStarting = false;
    renderFilters();
  }
}

async function toggleList(id, enabled) {
  if (state.listPending.has(id)) return;
  state.listPending.add(id);
  state.listSig = '';
  renderFilters();
  try {
    const s = await api(`/api/lists/${encodeURIComponent(id)}/toggle`, { method: 'POST', body: { enabled } });
    applyState(s);
    const l = (s.lists || []).find(x => x.id === id);
    toast(`${enabled ? '已启用' : '已停用'} ${l ? l.name : '规则列表'}`, 'ok');
  } catch (e) {
    toast(e.message || '切换规则失败', 'err');
    await refreshState();
  } finally {
    state.listPending.delete(id);
    state.listSig = '';
    renderFilters();
  }
}

async function saveCustom() {
  if (!state.data || state.customSaving || !state.customDirty) return;
  state.customSaving = true;
  state.customValidation = null;
  renderFilters();
  try {
    const res = await api('/api/custom', { method: 'POST', body: { rules: el.customRules.value } });
    state.customDirty = false;
    state.customValidation = res.validation || null;
    state.listSig = '';
    applyState(res.state);
    const v = res.validation || {};
    const invalid = v.errors ? v.errors.length : 0;
    toast(invalid ? `已应用有效规则，${invalid} 行未采用` : `自定义规则已生效：${v.blocks || 0} 条屏蔽 · ${v.allows || 0} 条白名单`, invalid ? 'info' : 'ok');
  } catch (e) {
    toast(e.message || '保存规则失败', 'err');
  } finally {
    state.customSaving = false;
    renderFilters();
  }
}

async function clearLogs() {
  try {
    const s = await api('/api/logs/clear', { method: 'POST', body: {} });
    state.logs = [];
    state.logTotal = 0;
    state.logSig = '';
    state.logKey = '';
    state.logMaxId = 0;
    state.recent = [];
    state.recentSig = '';
    state.recentMaxId = 0;
    applyState(s);
    renderRecent(true);
    renderLogs(true);
    toast('请求日志已清空', 'ok');
  } catch (e) {
    toast(e.message || '清空日志失败', 'err');
  }
}

async function askClearLogs() {
  const ok = await confirmDialog({
    title: '清空请求日志？',
    text: '这会清空当前内存中的全部请求记录，但不会重置今日拦截统计。',
    confirmLabel: '清空日志',
    iconName: 'trash',
  });
  if (ok) await clearLogs();
}

async function toggleAutoStart() {
  if (!state.data || state.autoStartBusy) return;
  const next = !state.data.auto_start;
  state.autoStartBusy = true;
  renderSettings();
  try {
    const s = await api('/api/settings/autostart', { method: 'POST', body: { enabled: next } });
    applyState(s);
    toast(next ? '已开启开机自动启动' : '已关闭开机自动启动', 'ok');
  } catch (e) {
    toast(e.message || '设置开机自启失败', 'err');
  } finally {
    state.autoStartBusy = false;
    renderSettings();
  }
}

async function askExit() {
  const ok = await confirmDialog({
    title: '退出 Hush？',
    text: '退出后会立即停止过滤并恢复系统代理，广告拦截将暂停，直到你再次打开 Hush。',
    confirmLabel: '退出并恢复代理',
    danger: true,
    iconName: 'power',
  });
  if (!ok) return;
  state.exited = true;
  if (pollTimer) clearTimeout(pollTimer);
  try {
    await api('/api/shutdown', { method: 'POST', body: {} });
  } catch (_) { /* the server may close before the response is parsed */ }
  el.goodbye.hidden = false;
}

async function postSimple(path, okMessage, toastType = 'ok') {
  try {
    await api(path, { method: 'POST', body: {} });
    if (okMessage) toast(okMessage, toastType);
  } catch (e) {
    toast(e.message || '操作失败', 'err');
  }
}

/* ------------------------------ Routing & events ------------------------------ */

const VIEW_META = {
  overview: { title: '总览' },
  logs: { title: '请求日志' },
  filters: { title: '过滤规则' },
  settings: { title: '设置' },
};

function go(view) {
  if (!VIEW_META[view]) view = 'overview';
  if (location.hash === '#/' + view) handleRoute();
  else location.hash = '#/' + view;
}

function closeSidebar() {
  document.body.classList.remove('sidebar-open');
}

function handleRoute() {
  let view = (location.hash || '').replace(/^#\/?/, '').split('?')[0] || 'overview';
  if (!VIEW_META[view]) view = 'overview';
  state.view = view;
  $$('.nav-item').forEach(a => a.classList.toggle('active', a.dataset.view === view));
  $$('.view').forEach(sec => sec.classList.toggle('active', sec.dataset.view === view));
  el.crumbCurrent.textContent = VIEW_META[view].title;
  document.title = `${VIEW_META[view].title} · Hush`;
  closeSidebar();
  window.scrollTo({ top: 0, behavior: 'auto' });
  if (view === 'overview') loadRecent();
  else if (view === 'logs') loadLogs();
}

function bindEvents() {
  window.addEventListener('hashchange', handleRoute);

  // Sidebar
  const savedCollapsed = (() => { try { return localStorage.getItem('hush.sidebar') === 'collapsed'; } catch (_) { return false; } })();
  el.appShell.classList.toggle('sidebar-collapsed', savedCollapsed);
  el.collapseBtn.addEventListener('click', () => {
    const collapsed = !el.appShell.classList.contains('sidebar-collapsed');
    el.appShell.classList.toggle('sidebar-collapsed', collapsed);
    try { localStorage.setItem('hush.sidebar', collapsed ? 'collapsed' : 'open'); } catch (_) { /* ignore */ }
  });
  el.mobileMenu.addEventListener('click', () => document.body.classList.add('sidebar-open'));
  el.sidebarScrim.addEventListener('click', closeSidebar);
  el.sidebar.addEventListener('click', (e) => { if (e.target.closest('.nav-item')) closeSidebar(); });

  // Topbar / hero
  el.masterSwitch.addEventListener('click', () => {
    if (!state.data) return;
    toggleProtection(!state.data.protection.enabled);
  });
  el.refreshBtn.addEventListener('click', async () => {
    const svg = el.refreshBtn.querySelector('svg');
    if (svg) svg.classList.add('spin');
    await refreshState();
    if (state.view === 'overview') await loadRecent();
    else if (state.view === 'logs') await loadLogs();
    setTimeout(() => { if (svg) svg.classList.remove('spin'); }, 350);
  });
  el.heroPrimary.addEventListener('click', () => {
    if (!state.data) return;
    if (state.data.protection.enabled) go('logs');
    else toggleProtection(true);
  });
  el.heroSecondary.addEventListener('click', () => {
    if (!state.data) return;
    if (el.heroSecondary.dataset.action === 'pause') toggleProtection(false);
    else go('filters');
  });
  el.noticeClose.addEventListener('click', () => {
    state.dismissedNotice = el.noticeText.textContent;
    el.noticeBar.hidden = true;
  });

  // Jump links rendered dynamically
  document.addEventListener('click', (e) => {
    const jump = e.target.closest('[data-goto]');
    if (jump) go(jump.dataset.goto);
  });

  // Logs view
  el.logFilterSeg.addEventListener('click', (e) => {
    const btn = e.target.closest('.seg-btn');
    if (!btn) return;
    state.logFilter = btn.dataset.filter || 'all';
    state.logSig = '';
    renderLogs(true);
    loadLogs();
  });
  el.logSearch.addEventListener('input', () => {
    state.logQuery = el.logSearch.value;
    el.logSearchClear.hidden = !state.logQuery;
    clearTimeout(state.logDebounce);
    state.logDebounce = setTimeout(() => { state.logSig = ''; loadLogs(); }, 180);
  });
  el.logSearchClear.addEventListener('click', () => {
    el.logSearch.value = '';
    state.logQuery = '';
    el.logSearchClear.hidden = true;
    state.logSig = '';
    loadLogs();
    el.logSearch.focus();
  });
  el.clearLogsBtn.addEventListener('click', askClearLogs);
  el.clearLogsSettingsBtn.addEventListener('click', askClearLogs);

  // Filters view
  el.updateAllBtn.addEventListener('click', manualUpdate);
  el.ruleList.addEventListener('click', (e) => {
    const sw = e.target.closest('[data-list-toggle]');
    if (!sw || sw.disabled) return;
    const id = sw.dataset.listToggle;
    const next = sw.getAttribute('aria-checked') !== 'true';
    toggleList(id, next);
  });
  el.customRules.addEventListener('input', () => {
    if (!state.customDirty) {
      state.customDirty = true;
      state.customValidation = null;
      renderFilters();
    }
  });
  el.customSaveBtn.addEventListener('click', saveCustom);

  // Settings view
  el.autoStartSwitch.addEventListener('click', toggleAutoStart);
  el.openWindowBtn.addEventListener('click', () => postSimple('/api/open-ui', '已在新窗口中打开 Hush'));
  el.pauseProtectBtn.addEventListener('click', () => {
    if (!state.data) return;
    toggleProtection(!state.data.protection.enabled);
  });
  el.openDataBtn.addEventListener('click', () => postSimple('/api/open-data', '已打开数据目录'));
  el.exitBtn.addEventListener('click', askExit);

  // Modal
  el.modalCancel.addEventListener('click', () => closeModal(false));
  el.modalConfirm.addEventListener('click', () => closeModal(true));
  el.modal.addEventListener('click', (e) => { if (e.target === el.modal) closeModal(false); });
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') {
      if (!el.modal.hidden) closeModal(false);
      else closeSidebar();
    }
  });

  // Refresh immediately when the window becomes visible again
  document.addEventListener('visibilitychange', () => {
    if (!document.hidden && !state.exited) {
      refreshState().then(() => {
        if (state.view === 'overview') loadRecent();
        else if (state.view === 'logs') loadLogs();
      });
    }
  });
  window.addEventListener('beforeunload', () => { /* protection stays alive in the tray */ });
}

function init() {
  el.appShell = $('#appShell');
  el.sidebar = $('#sidebar');
  el.sidebarScrim = $('#sidebarScrim');
  el.collapseBtn = $('#collapseBtn');
  el.mobileMenu = $('#mobileMenu');
  el.crumbCurrent = $('#crumbCurrent');
  el.proxyPill = $('#proxyPill');
  el.proxyPillText = $('#proxyPillText');
  el.refreshBtn = $('#refreshBtn');
  el.masterSwitch = $('#masterSwitch');
  el.masterLabel = $('#masterLabel');
  el.noticeBar = $('#noticeBar');
  el.noticeText = $('#noticeText');
  el.noticeClose = $('#noticeClose');
  el.navLogsCount = $('#navLogsCount');
  el.sideStatus = $('#sideStatus');
  el.sideTitle = $('#sideTitle');
  el.sideMeta = $('#sideMeta');
  el.sideProxyAddr = $('#sideProxyAddr');
  el.sideVersion = $('#sideVersion');
  el.toastStack = $('#toastStack');
  el.modal = $('#modal');
  el.modalTitle = $('#modalTitle');
  el.modalText = $('#modalText');
  el.modalIcon = $('#modalIcon');
  el.modalCancel = $('#modalCancel');
  el.modalConfirm = $('#modalConfirm');
  el.goodbye = $('#goodbye');

  const root = $('#viewRoot');
  root.innerHTML = overviewHTML() + logsHTML() + filtersHTML() + settingsHTML();

  // Overview
  el.hero = $('#hero');
  el.heroStatusText = $('#heroStatusText');
  el.heroKicker = $('#heroKicker');
  el.heroTitle = $('#heroTitle');
  el.heroDesc = $('#heroDesc');
  el.heroPrimary = $('#heroPrimary');
  el.heroSecondary = $('#heroSecondary');
  el.heroChip = $('#heroChip');
  el.heroDate = $('#heroDate');
  el.heroBig = $('#heroBig');
  el.heroRate = $('#heroRate');
  el.heroRateSub = $('#heroRateSub');
  el.heroSession = $('#heroSession');
  el.flowProxy = $('#flowProxy');
  el.metricTodayTotal = $('#metricTodayTotal');
  el.metricSession = $('#metricSession');
  el.metricRules = $('#metricRules');
  el.metricRulesSub = $('#metricRulesSub');
  el.metricUptime = $('#metricUptime');
  el.chartBars = $('#chartBars');
  el.chartEmpty = $('#chartEmpty');
  el.chartAxisStart = $('#chartAxisStart');
  el.chartAxisMid = $('#chartAxisMid');
  el.recentList = $('#recentList');
  el.coverageSub = $('#coverageSub');
  el.coverageList = $('#coverageList');

  // Logs
  el.logFilterSeg = $('#logFilterSeg');
  el.logTbody = $('#logTbody');
  el.logSearch = $('#logSearch');
  el.logSearchClear = $('#logSearchClear');
  el.logToolbarCount = $('#logToolbarCount');
  el.segAll = $('#segAll');
  el.clearLogsBtn = $('#clearLogsBtn');

  // Filters
  el.updateAllBtn = $('#updateAllBtn');
  el.updateAllLabel = $('#updateAllLabel');
  el.updateBanner = $('#updateBanner');
  el.updateBannerIcon = $('#updateBannerIcon');
  el.updateBannerText = $('#updateBannerText');
  el.updateBannerTime = $('#updateBannerTime');
  el.ruleList = $('#ruleList');
  el.customBadge = $('#customBadge');
  el.customRules = $('#customRules');
  el.customHint = $('#customHint');
  el.customSaveBtn = $('#customSaveBtn');
  el.customErrors = $('#customErrors');

  // Settings
  el.aboutVersion = $('#aboutVersion');
  el.autoStartSwitch = $('#autoStartSwitch');
  el.openWindowBtn = $('#openWindowBtn');
  el.kvProxy = $('#kvProxy');
  el.kvApi = $('#kvApi');
  el.kvOwned = $('#kvOwned');
  el.kvUpstream = $('#kvUpstream');
  el.pauseProtectBtn = $('#pauseProtectBtn');
  el.proxySwitchDesc = $('#proxySwitchDesc');
  el.dataDirText = $('#dataDirText');
  el.openDataBtn = $('#openDataBtn');
  el.clearLogsSettingsBtn = $('#clearLogsSettingsBtn');
  el.factExe = $('#factExe');
  el.factMem = $('#factMem');
  el.factRuntime = $('#factRuntime');
  el.exitBtn = $('#exitBtn');

  bindEvents();
  handleRoute();
  pollTick();
  setInterval(updateUptime, 1000);
}

document.addEventListener('DOMContentLoaded', init);