<div align="center">

<img src="doc/public/logo.png" width="88" alt="FLYX-BBLB" />

# FLYX-BBLB

**FLYX-BBLB 私人版 — 纯转发管理面板**

只管理自己的服务器、隧道和端口转发规则，不包含节点搭建、订阅、多用户或面板共享。

[![Release](https://img.shields.io/github/v/release/BBLB-Byte/FLYX-BBLB?style=flat-square&color=111827)](https://github.com/BBLB-Byte/FLYX-BBLB/releases)
[![License](https://img.shields.io/github/license/BBLB-Byte/FLYX-BBLB?style=flat-square&color=2563eb)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.25-00ADD8?style=flat-square&logo=go&logoColor=white)](go-backend/go.mod)
[![React](https://img.shields.io/badge/React-Vite%20%2B%20Tailwind-61DAFB?style=flat-square&logo=react&logoColor=111827)](vite-frontend/package.json)

**简体中文** · [English](README_EN.md)

[📖 使用文档](https://bblb-byte.github.io/FLYX-BBLB/) · [⚡ 快速上手](https://bblb-byte.github.io/FLYX-BBLB/guide/getting-started) · [📦 下载发布](https://github.com/BBLB-Byte/FLYX-BBLB/releases)

</div>

---

## 当前版本：2.1.3

2.1.3 修复管理员清理任务重试：指定 `taskKey` 时直接执行目标任务，不会被其他到期任务占用 20 条批次；不带 `taskKey` 时循环处理本次重置的全部任务，后台每批 20 条的限制保持不变。接口现在会明确返回成功、失败、部分完成和剩余数量，执行错误不再被忽略；手动与后台重试并发时不会重复下发清理命令。

2.0.0 是 1.1.0 纯转发精简之后的里程碑汇总版本：按入口部署状态、后台任务状态、首页聚合接口（转发 / 服务器 / 隧道）、大文件拆分和一致性回归测试都已包含在内；本版本补上转发批量操作 hook 与服务器监控弹窗组件拆分，并新增多入口离线 / 重连一致性测试。

1.1.10 首页改用新的 `dashboard/overview` 聚合接口，不再每 15 秒拉取完整服务器与隧道列表（300 台服务器 + 300 条隧道的本地基准：响应体约 437 KB → 35 KB，耗时约 15 ms → 2 ms）；系统设置页的升级逻辑抽为独立 hook，页面行为不变。

1.1.9 在「设置 → 系统与升级 → 后台任务」显示待清理重试、流量保护、延迟与路由探测、重连探测、Gist 备份和 nftables 流量采集的最近运行时间、耗时、最近成功时间、连续失败次数与最后一次错误。

1.1.8 转发规则按入口展示最近部署状态：已同步 / 待同步 / 同步失败、上次成功时间、待同步原因与连续重试次数；列表在入口待同步或失败时显示警告标记，切换隧道或删除规则 / 服务器 / 隧道时清理对应记录。

1.1.7 删除 1.1.0 移除入口后已无任何引用的旧内核 / 入站 / 订阅 / 共享处理器与后台循环（1372 行），保留旧表、旧服务名解析与共享记录对账等升级兼容逻辑。

1.1.6 修复 NY 导入丢失非法片段、行号偏移与 IPv6 目标被拒的问题；创建失败回滚覆盖“命令已执行但响应超时”的入口并支持延迟应答；清理任务支持删除服务器时级联清理、并发互斥、失败退避与管理员查看/手动重试；首页最近转发规则按创建时间排序，待处理与到期数量改用完整总数。

1.1.5 把剩余大文件按职责拆分：转发、服务器、系统设置、隧道页以及服务器 / 隧道监控页抽出独立 hook、模型与组件文件，Agent 的 websocket 上报器拆成 7 个文件；页面与协议行为不变。

1.1.4 新增首页转发聚合接口，首页概览不再每 15 秒拉取完整转发列表；流量统计区标注统计口径与更新时间；前端 API 按业务域拆分并清理已移除功能的接口与演示数据；补充暂停规则重放与重连不重复创建服务的回归测试，PostgreSQL 契约测试改为覆盖全部用例。

1.1.3 修复多入口转发创建失败后的运行态回滚并增加待重试清理；批量导入逐行显示警告、规则名和汇总数量；首页为服务器、隧道、转发规则和周期流量增加时效提示与局部重试；补齐 E2E 导航用例并统一代码换行格式。

1.1.2 修复纯转发精简过程中误删的保留功能：恢复服务器监控详情入口、HTTP / TLS / SOCKS 屏蔽协议开关、首页服务器延迟与周期流量及到期提醒，并恢复状态页主题开发文档。

1.1.1 恢复并适配了首页流量统计：服务器周期总流量、转发累计流量、24 小时 / 30 天 / 12 个月趋势图，以及转发规则流量排行。

1.1.0 将面板收敛为 **个人纯转发工具**：

- 删除“节点 / 入站 / 代理内核”功能及服务器页的“内核”标签。
- 删除订阅、用户管理、普通用户门户、面板共享和依赖入站节点的“中转”页面。
- 新增服务器时不再强制填写 IPv4 / IPv6 / 域名；安装 Agent 后会自动探测并回填。
- 新增服务器地址支持手动覆盖，手动地址不会被自动探测覆盖。
- README、使用文档、在线演示和接口范围同步改为纯转发私人版。

完整变更见 [更新日志](doc/changelog.md)。

## 保留的功能

- **服务器与 Agent**：添加服务器、生成安装命令、在线状态、Agent 升级/回退、调优、监控与到期提醒。
- **地址自动探测**：Agent 上报系统主机名、域名和网卡地址；面板结合 Agent 的 WebSocket 来源地址与公网 IP 探测，自动填充空白的 IPv4 / IPv6 / 域名。
- **隧道**：入口、出口、多跳链路、IPv4/IPv6 偏好、隧道诊断和质量监控。
- **转发规则**：TCP/UDP 端口转发、批量启停、排序、导入导出（逐行显示下发警告）、流量统计、失败诊断和重新下发。
- **转发引擎**：Agent 模式与 nftables 模式；保留现有转发协议能力。
- **个人管理员模式**：只有一个管理员账号；支持密码、通行证密钥和 GitHub 登录。
- **运维**：通知、公开状态页、JSON / Gist 备份、PostgreSQL、面板 HTTPS 安装和面板内升级。

## 已移除的范围

| 功能 | 状态 |
| --- | --- |
| 代理节点 / 入站 / Xray、sing-box、Snell、Mieru 等内核管理 | 已从界面和 API 移除 |
| 订阅、节点组、订阅源、订阅模板 | 已移除 |
| 多用户、普通用户门户、用户配额与规则分配 | 已移除 |
| 面板共享 / 联邦共享 / 远程服务器导入 | 已移除 |
| 依赖入站节点的“中转”页面 | 已移除 |

为兼容已有数据库，底层历史表和转发运行时所需的内部类型仍保留，但已移除功能的页面和接口不会再注册或对外提供。

## 快速安装

### 1. 安装面板

服务器需要 Linux、Docker 和 Docker Compose：

```bash
curl -L https://github.com/BBLB-Byte/FLYX-BBLB/releases/latest/download/panel_install.sh -o panel_install.sh \
  && chmod +x panel_install.sh \
  && ./panel_install.sh
```

默认访问地址为 `http://<面板服务器IP>:6366`，默认账号为 `admin_user / admin_user`，首次登录后请立即修改账号密码。

安装脚本同时提供面板更新、卸载、PostgreSQL 迁移和 HTTPS 配置菜单。详细说明见 [安装面板](https://bblb-byte.github.io/FLYX-BBLB/guide/install)。

### 2. 配置面板后端地址

进入 **设置 → 基本 → 面板后端地址**，填写 Agent 可以访问的面板地址，例如：

```text
203.0.113.10:6365
panel.example.com:6365
```

### 3. 添加服务器并安装 Agent

进入 **服务器 → 新建服务器**。名称必填，IPv4、IPv6、域名都可以留空。创建后打开“安装命令”，把生成的命令复制到目标 Linux 服务器以 root 执行。

Agent 上线后，面板会自动回填探测到的地址；如果需要指定出口地址，也可以随时在服务器编辑窗口手动填写，手动值优先。

### 4. 创建隧道和转发规则

1. 在 **隧道** 页创建入口到出口的转发隧道，可按需配置多跳链路。
2. 在 **转发规则** 页创建规则，把入口端口转发到目标地址。
3. 规则的启用、暂停、诊断、重新下发和流量统计都在同一页完成。

## 文档

- [基本概念](https://bblb-byte.github.io/FLYX-BBLB/guide/concepts)
- [快速上手](https://bblb-byte.github.io/FLYX-BBLB/guide/getting-started)
- [安装面板](https://bblb-byte.github.io/FLYX-BBLB/guide/install)
- [安装 Agent](https://bblb-byte.github.io/FLYX-BBLB/guide/agent)
- [服务器设置与自动探测](https://bblb-byte.github.io/FLYX-BBLB/guide/servers)
- [隧道与转发规则](https://bblb-byte.github.io/FLYX-BBLB/guide/forward)
- [备份与恢复](https://bblb-byte.github.io/FLYX-BBLB/guide/backup)
- [常见问题](https://bblb-byte.github.io/FLYX-BBLB/guide/faq)

## 从 1.0.x 升级

- 面板与 Agent 都建议升级到 1.1.0；自动地址探测需要新版 Agent 的扩展上报。
- 旧数据库可以直接继续使用，无需手工删表。
- 升级后原节点、订阅、用户和共享入口会被移除；转发规则、隧道、服务器和系统配置保留。

## 开源许可与说明

- 项目基于 GPLv3 发布，版权与第三方归属见 [LICENSE](LICENSE)、[LICENSE-APACHE](LICENSE-APACHE) 和 [NOTICE](NOTICE)。
- 本项目仅用于个人学习、研究和合法的网络管理。请自行遵守所在地区的法律法规。
