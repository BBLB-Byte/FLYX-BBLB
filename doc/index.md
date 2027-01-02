---
layout: home

hero:
  name: FLYX-BBLB
  text: 纯转发管理面板
  tagline: FLYX-BBLB 私人版：只管理自己的服务器、隧道和端口转发规则
  actions:
    - theme: brand
      text: 快速上手
      link: /guide/getting-started
    - theme: alt
      text: 在线演示
      link: https://bblb-byte.github.io/FLYX-BBLB/demo/
    - theme: alt
      text: 基本概念
      link: /guide/concepts
    - theme: alt
      text: GitHub
      link: https://github.com/BBLB-Byte/FLYX-BBLB

features:
  - title: 只保留转发所需功能
    details: 面板只围绕服务器、隧道、转发规则和监控展开，不再包含代理节点、入站内核、订阅、多用户和面板共享。
  - title: Agent 自动探测服务器地址
    details: 新建服务器时 IPv4、IPv6、域名都可以留空。Agent 安装上线后会上报主机名、域名和网卡地址，面板还会结合连接来源与公网探测自动回填。
  - title: 跨服务器隧道
    details: 配置入口到出口的转发隧道，支持多跳链路、IPv4/IPv6 偏好、诊断和隧道质量监控。
  - title: 端口转发规则
    details: 管理入口端口到目标地址的 TCP/UDP 转发，严格校验 IPv4、域名、带方括号的 IPv6 目标和导入端口/字段，支持批量启停、排序、导入导出（逐行显示下发警告）、流量统计和失败诊断。
  - title: 首页流量总览
    details: 首页汇总服务器周期流量和转发累计流量，提供 24 小时 / 30 天 / 12 个月趋势图与转发规则流量排行。
  - title: Agent 与 nftables 两种下发方式
    details: 既可以用 Agent 管理远程服务器，也可以使用 nftables 模式由面板经 SSH 下发纯转发规则；失败的回滚清理任务自动退避重试，管理员可按单条或全部立即重试并查看剩余数量。
  - title: 个人管理员模式
    details: 只保留一个管理员账号，支持密码、通行证密钥和 GitHub 登录，不创建普通用户或分配用户配额。
  - title: 安装与运维
    details: 一键安装脚本支持 Docker、更新、卸载、PostgreSQL 迁移和域名 HTTPS；提供通知、状态页、备份恢复与面板内升级。
  - title: 清楚的变更记录
    details: 每个版本在更新日志中记录功能范围、升级要求和兼容性变化，公开在 GitHub Releases。
---

## 文档入口

- [基本概念](/guide/concepts)
- [快速上手](/guide/getting-started)
- [安装面板](/guide/install)
- [安装 Agent](/guide/agent)
- [服务器与自动探测](/guide/servers)
- [隧道与转发规则](/guide/forward)
- [更新日志](/changelog)
