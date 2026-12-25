# Hush

一个免安装、轻量的 Windows 广告拦截应用：单个 `Hush.exe`、本机 HTTP 代理、Edge 应用窗口与系统托盘常驻。不基于 Electron，不需要管理员权限，不安装根证书，也不解密 HTTPS。

- 版本：1.0.1
- 可执行文件：`Hush.exe`（约 7.1 MB，Windows x64）
- 技术栈：Go 1.24 标准库，零第三方依赖；界面为原生 HTML / CSS / JavaScript，全部嵌入 exe

## 快速开始

1. 把 `Hush.exe` 放到一个可写的文件夹，双击运行。首次运行会在 exe 旁边创建 `Hush-data` 数据目录。
2. Hush 会启动本地界面与过滤代理，打开一个独立的 Edge 应用窗口，并在系统托盘常驻。若系统里已有手动 HTTP 代理，它会记住并在 Hush 之上串联转发。
3. 默认自动开启保护：接管当前用户的 Windows 系统代理，并把广告、统计和追踪域名交给本地规则判断。
4. 首次启动约半秒后自动下载外部规则列表（AdGuard Base、AdGuard 中文、EasyPrivacy、Peter Lowe's List），需要联网，通常几十秒内完成；内置的 330 条核心规则离线即可用。下载完成后即生效，无需重启。

不需要安装，也不需要 .NET、Node 或 Go 运行时。系统要求 Windows 10/11 x64，并建议安装 Microsoft Edge（用于独立应用窗口；未找到 Edge 时会回退到默认浏览器）。

## 它如何工作

```
浏览器 → Hush 本地代理（127.0.0.1:17891）→ 互联网
```

- 系统代理（仅当前用户）把 HTTP 与 HTTPS 流量交给本机 Hush。
- HTTP 请求命中所选规则时，Hush 直接返回 `403` 拦截页；未命中的请求透明转发。
- HTTPS 只根据 `CONNECT` 请求里的域名判断：命中时直接返回 `403` 并拒绝建隧道，否则建立 TCP 隧道原样转发。
- 因此 Hush 只做**域名级过滤**，看不到也不修改 HTTPS 页面内容，不需要安装任何证书。
- 关闭窗口不会退出：保护在后台继续，单击托盘图标可重新打开窗口，右键菜单可暂停保护或退出并恢复代理。界面窗口首次打开时居中显示在主屏工作区；从托盘退出时会一并关闭前端窗口。
- 托盘右键菜单为 Win11 风格自绘卡片（`tray_menu_windows.go`，纯 GDI）：白底圆角、灰色标题 `Hush`、状态行（保护已开启 / 已暂停 / 正在启动）、细分隔线、圆角悬停高亮、绿色对勾；菜单项为「打开 Hush」「启用保护」（勾选 = 保护已开启，点击切换暂停/恢复）「退出 Hush（恢复代理）」，按系统 DPI 缩放。
- 退出应用不会改变“希望开启保护”的配置；下次打开时仍会自动开启保护。暂停保护则会立即恢复系统代理，并把“已暂停”状态记入配置。

## 界面

界面采用暖白底、近黑正文、淡紫/蜜桃/天蓝渐变、磨砂卡片与等宽元信息，视觉语言参考 Codex 官网；没有使用任何 OpenAI 商标、字体或图片。

- **总览**：今日拦截数与拦截率、今日请求、本次会话拦截、生效规则、运行时长、最近 30 分钟堆叠柱状图、最近拦截、当前规则与请求流向。
- **请求日志**：全部 / 已拦截 / 已放行 / 失败筛选，按域名、规则或来源搜索；只保存在内存中，最多 1,500 条，重启后清空，不写入磁盘。
- **过滤规则**：规则列表开关、更新状态与最近一次更新摘要、自定义规则编辑与逐行错误提示。
- **设置**：开机自启、重新打开窗口、系统代理状态与上游链路、打开数据目录、清空日志、关于信息与退出。

## 规则

### 内置与可下载列表

| 列表 | 默认 | 内容 | 来源与许可 |
| --- | --- | --- | --- |
| Hush 核心规则 | 启用（不可关闭） | 330 条精选广告、统计与追踪域名，离线可用 | 随 Hush 提供 |
| AdGuard Base | 启用 | 通用广告过滤域名 | AdGuard Filters，GPL-3.0 |
| AdGuard 中文 | 启用 | 面向中文网站的广告域名 | AdGuard Filters，GPL-3.0 |
| EasyPrivacy | 启用 | 统计、追踪像素与遥测域名 | EasyList，CC BY-SA 3.0 |
| Peter Lowe's List | 启用 | 精简的广告服务器域名清单 | Peter Lowe，许可见项目主页 |
| AdGuard Tracking Protection | 默认关闭 | 更全面的追踪拦截，原始列表约 19 MB | AdGuard Filters，GPL-3.0 |

首次启动自动更新后，上述 5 个默认列表合计约 11.4 万条域名规则（会随上游更新变化）。已启用列表在启动后约 24 小时过期并自动检查更新；也可以随时点击“检查更新”。列表下载支持 `ETag` / `If-Modified-Since` 条件请求、主源失败时回退镜像、40 MB 大小上限，并且**不走系统代理**（只使用接管前记录的上游代理或直连），避免经过 Hush 自己形成回环。下载后的域名缓存保存在数据目录的 `lists\<id>.block` 与 `.allow`。

### 支持的规则写法

每行一条，自定义规则和下载列表使用同一套域名级解析：

```text
example.com                  屏蔽 example.com 及其所有子域名
||ads.example.com^           Adblock 域名规则，同样作用于子域名
@@||example.com^             将该域名及其子域名加入白名单
0.0.0.0 tracker.example      hosts 文件写法（也支持 127.0.0.1 / :: / ::1）
||metrics.example^$important 仅含 $important 或 $all 的域名规则
! 注释                       以 ! 或 # 开头的行会被忽略
```

匹配时从完整主机名逐级向后缀查找：更具体的子域规则优先于父域，同一域名下白名单优先于屏蔽规则。例如 `ads.example.com` 可以单独拉黑，而 `cdn.example.com` 可以单独放行。

**不会生效的写法**：元素隐藏（`##`、`#@#`）、路径、通配符、查询字符串、正则，以及 `$third-party`、`$document` 等修饰符。Hush 不会为了“尽量拦截”而忽略这些修饰符，以免整域误杀；这类行在解析时计为“忽略”。自定义规则上限约 128 KB；保存时返回最多 8 条带行号的中文错误，其余有效规则照常生效。

## 系统代理与恢复

Hush 只读写当前用户注册表：

```text
HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings
  ProxyEnable / ProxyServer / ProxyOverride / AutoConfigURL
```

- 接管前把上述 4 个值的原始类型、数据及“原本不存在”的状态完整写入 `Hush-data\proxy_backup.json`，再写入 `ProxyServer=127.0.0.1:17891`、`ProxyEnable=1` 与绕过表，并移除 `AutoConfigURL`（接管期间不执行 PAC）。
- 绕过表包含 `<local>`、`localhost`、`127.*`、`[::1]`、私网段与 `*.local`。
- 暂停或退出时，只有当前代理仍然指向 Hush、且没有新的 `AutoConfigURL` 时才恢复原始 4 个值；若发现其他程序改过代理，Hush 保留当前设置并给出提示，不覆盖用户的新配置。
- 进程被强制结束后，如果注册表仍指向旧 Hush，下次启动会复用原备份继续接管，并在恢复时回到最初的值。
- 如果接管前存在手动 HTTP 代理，Hush 会把请求经原代理的 `CONNECT` 串联转发，退出时原样恢复；仅 SOCKS 的配置不会用于上游，但仍会被原样恢复。
- 所有修改都通过 `InternetSetOptionW` 通知 Windows 刷新代理设置；不修改 hosts 文件，不需要管理员权限。

## 数据目录

默认是 exe 同级的 `Hush-data`；如果该目录不可写（例如放在 `Program Files`），会回退到 `%LOCALAPPDATA%\Hush\data`。也可以用 `--data-dir` 指定。

| 文件 | 说明 |
| --- | --- |
| `config.json` | 期望的保护状态、自定义规则、开机自启与列表开关；升级时按列表 ID 合并新旧配置 |
| `stats.json` | 今日统计（日期变化时重置） |
| `lists\<id>.block` / `.allow` | 编译后的域名缓存 |
| `proxy_backup.json` | 仅接管期间存在的原始系统代理备份 |
| `runtime.json` | 仅运行期间存在的本地 API / 代理端口与进程号 |
| `hush.log` | 运行日志，超过约 1.5 MB 轮转为 `hush.log.old` |
| `ui-profile\` | Edge 应用窗口的独立浏览器配置目录 |

删除 `Hush-data` 即可清空全部配置、缓存与统计。Hush 不收集、不上传任何浏览记录；唯一的对外网络访问是下载规则列表。

## 命令行参数

| 参数 | 说明 |
| --- | --- |
| `--data-dir <路径>` | 指定数据目录；也可用环境变量 `HUSH_DATA_DIR` |
| `--api-port <端口>` | 本地界面端口，默认 `17890`；被占用时自动向后尝试最多 40 个端口 |
| `--proxy-port <端口>` | 本地代理端口，默认 `17891`；同样自动顺延并跳过 API 端口 |
| `--minimized` | 启动时不打开窗口，仅驻留托盘（开机自启使用） |
| `--no-browser` | 启动时不打开窗口 |
| `--no-tray` | 不创建托盘图标 |
| `--no-system-proxy` | 安全模式：不读取也不修改系统代理，只在本机端口上过滤，适合测试或排错 |
| `--no-single-instance` | 允许运行多个实例（测试用） |
| `--version` | 输出版本号后退出 |

正常启动时只允许一个 Hush 实例：再次运行 `Hush.exe` 会把已运行实例的窗口带到前台。`--no-system-proxy` 模式不占用单实例互斥量，方便与正式实例同时调试。

## 本地接口与安全

- 界面服务与代理只监听 `127.0.0.1`。
- 除 `GET /api/health` 外，所有 `/api/*` 都要求请求头 `X-Hush-Token`；该随机令牌每次启动重新生成，并注入首页的 `<meta name="hush-token">`。
- 校验 `Host` 必须为 `127.0.0.1:<端口>` 或 `localhost:<端口>`；带 `Origin` 的请求还要求同源；不发送 CORS 跨域许可；响应使用 `Cache-Control: no-store`。
- 页面 CSP 为 `default-src 'self'`，不加载任何外部脚本、样式、字体或图片；所有动态文本在写入页面前都会转义。
- 主要接口：`GET /api/state`、`POST /api/protection`、`GET /api/logs`、`POST /api/logs/clear`、`POST /api/lists/update`、`POST /api/lists/{id}/toggle`、`POST /api/custom`、`POST /api/settings/autostart`、`POST /api/open-ui`、`POST /api/open-data`、`POST /api/shutdown`。

## 从源码构建

需要 Go 1.24 或更新版本（源码在 `source\`，`go.mod` 无第三方依赖）：

```powershell
cd source
go test ./...
go build -trimpath -ldflags "-H=windowsgui -s -w" -o ..\Hush.exe .
```

`web\*`、`assets\core_domains.txt`、`assets\icon.ico` 与 `assets\icon.svg` 均通过 `go:embed` 嵌入 exe。

## 已知限制

- 仅支持 Windows x64；仅支持域名级拦截。与页面同域名的第一方广告、脚本注入式广告无法拦截；被拦截域名如果是网站正常运行所必需，页面可能出现功能缺失。
- 只影响遵循 Windows 系统代理的应用。自己单独设置代理的软件、不读取系统代理的浏览器配置，或使用 QUIC/UDP 自行绕过代理的连接，不经过 Hush。
- 不解析 HTTPS 内容，因此看不到 URL 路径级规则，也不支持 HTTPS 中间人证书方案。
- 外部列表首次下载依赖网络；网络不可用时仍可使用内置核心规则。
- 日志只保存在内存中，退出或重启后清空；清空日志不会重置统计。
- 开启“开机自动启动”后，如果要删除或移动 Hush 文件夹，请先在设置中关闭该开关；直接删除会留下指向旧路径的当前用户 Run 项（`HKCU\Software\Microsoft\Windows\CurrentVersion\Run` 下的 `Hush`）。退出前也请先暂停或退出应用，让系统代理恢复原状。
- exe 未做代码签名，Windows SmartScreen 可能在首次运行时提示未知发布者；资源管理器中的 exe 文件图标是系统默认程序图标（界面与托盘使用内置的 Hush 标识）。
- 未针对多用户同时登录、企业组策略代理或带认证的上游代理做适配。

## 第三方与致谢

- 功能思路参考了 [Zen](https://github.com/anfragment/zen)、AdGuard Home 与 uBlock Origin；Hush 没有复用它们的 Wails、证书或页面过滤代码，只实现了独立的 Go 标准库代理与域名过滤。
- 规则列表来自 AdGuard Filters、EasyList 与 Peter Lowe's List，详细署名和许可见 `THIRD_PARTY_NOTICES.md`。
- 界面视觉语言参考 Codex 官网的暖白纸感、细描边与柔和渐变；所有图标与标识均为本地自绘，与 OpenAI / Codex 无关联，也未获得其背书。