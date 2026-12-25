# Third-Party Notices / 第三方声明

Hush 的程序代码（`source\` 与 `Hush.exe`）只使用 Go 标准库，不包含任何第三方 Go 模块或 JavaScript 库。但 Hush 会在运行时下载、解析并应用社区维护的域名列表，并在界面设计上参考了公开的视觉语言。相关归属与许可说明如下。

## 规则列表

以下列表由 Hush 从各自官方地址或其 CDN（jsDelivr、raw.githubusercontent.com）下载，仅在本机用于域名级过滤；Hush 不修改列表内容，也不随安装包分发其完整副本。许可信息以各项目仓库当前标注为准。

### AdGuard Filters（AdGuard Base、AdGuard 中文、AdGuard Tracking Protection）

- 项目：AdGuard Filters — https://github.com/AdguardTeam/AdGuardFilters
- 权利归属：AdGuard Software Ltd. 及 AdGuard Filters 贡献者
- 许可：GNU General Public License v3.0（GPL-3.0） — https://www.gnu.org/licenses/gpl-3.0.html
- 使用文件：
  - `filters/filter_2_Base/filter.txt`（AdGuard Base）
  - `filters/filter_224_Chinese/filter.txt`（AdGuard 中文）
  - `filters/filter_3_Spyware/filter.txt`（AdGuard Tracking Protection，默认关闭）
- 说明：Hush 只读取其中的域名规则，不链接或改写 AdGuard 的程序代码；过滤器列表的 GPL-3.0 许可适用于这些列表文件本身。AdGuard 名称与相关标识归其权利人所有，Hush 与 AdGuard 无关联。

### EasyPrivacy

- 项目：EasyPrivacy / EasyList — https://easylist.to/
- 项目仓库：https://github.com/easylist/easylist
- 权利归属：EasyList 作者及贡献者
- 许可：Creative Commons Attribution-ShareAlike 3.0 Unported（CC BY-SA 3.0） — https://creativecommons.org/licenses/by-sa/3.0/
- 使用地址：https://easylist.to/easylist/easyprivacy.txt
- 说明：Hush 未获得 EasyList 作者的背书或认证。

### Peter Lowe's Ad and tracking server list

- 项目主页：https://pgl.yoyo.org/adservers/
- 权利归属：Peter Lowe
- 许可与使用条款：见项目主页（Hush 配置中的许可字段标注为“见项目主页”）
- 使用地址：https://pgl.yoyo.org/adservers/serverlist.php?hostformat=adblockplus&showintro=0&mimetype=plaintext
- 说明：Hush 未获得作者的背书或认证。

### Hush 核心规则

`source\assets\core_domains.txt` 中随程序内置的 330 条域名由 Hush 项目手工整理，作为首次运行、离线情况下的初始广告与追踪域名集合。第三方规则的许可与版权仍归各自作者所有；如权利人对内置清单中的条目有异议，可直接删除对应域名后重新构建。

## 概念与设计参考

- **Zen**（https://github.com/anfragment/zen）：系统级代理式广告拦截的产品思路参考。Hush 没有复用其 Wails 外壳、根证书安装方案或代码。
- **AdGuard Home** 与 **uBlock Origin**：过滤列表组织、域名级匹配与白名单优先的公开设计思路参考。Hush 没有复制其代码。
- **Codex 官网**（https://openai.com/codex/）：界面采用暖白底、近黑正文、淡紫/蜜桃/天蓝渐变、白色圆角卡片、磨砂图层与等宽小标签的克制的视觉语言，作为风格参考。Hush 没有使用 OpenAI 或 Codex 的商标、Logo、字体、图片或页面代码，与 OpenAI 无关联，也未获得其背书。Hush 的标识与全部界面图标均为本地自绘。

## 运行时

### Go 标准库

`Hush.exe` 静态链接了 Go 运行时与标准库的一部分。

```text
Copyright (c) 2009 The Go Authors. All rights reserved.

Redistribution and use in source and binary forms, with or without
modification, are permitted provided that the following conditions are
met:

   * Redistributions of source code must retain the above copyright
notice, this list of conditions and the following disclaimer.
   * Redistributions in binary form must reproduce the above
copyright notice, this list of conditions and the following disclaimer
in the documentation and/or other materials provided with the
distribution.
   * Neither the name of Google LLC nor the names of its
contributors may be used to endorse or promote products derived from
this software without specific prior written permission.

THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS
"AS IS" AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT
LIMITED TO, THE IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR
A PARTICULAR PURPOSE ARE DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT
OWNER OR CONTRIBUTORS BE LIABLE FOR ANY DIRECT, INDIRECT, INCIDENTAL,
SPECIAL, EXEMPLARY, OR CONSEQUENTIAL DAMAGES (INCLUDING, BUT NOT
LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR SERVICES; LOSS OF USE,
DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER CAUSED AND ON ANY
THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY, OR TORT
(INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.
```

完整许可：https://go.dev/LICENSE

### Microsoft Edge

Hush 仅作为启动器调用系统已安装的 Microsoft Edge 来显示本地界面（`--app` 应用窗口模式），不随 Hush 分发 Edge 或其组件。Microsoft 与 Edge 是 Microsoft Corporation 的商标。