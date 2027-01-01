import { defineConfig } from "vitepress";

export default defineConfig({
  lang: "zh-CN",
  title: "FLYX-BBLB",
  description: "FLYX-BBLB 私人版 — 纯转发管理面板",
  base: "/FLYX-BBLB/",
  cleanUrls: true,
  lastUpdated: true,
  head: [["link", { rel: "icon", type: "image/png", href: "/FLYX-BBLB/logo.png" }]],
  themeConfig: {
    logo: "/logo.png",
    nav: [
      { text: "指南", link: "/guide/getting-started" },
      { text: "在线演示", link: "https://bblb-byte.github.io/FLYX-BBLB/demo/" },
      { text: "更新日志", link: "/changelog" },
      { text: "下载", link: "https://github.com/BBLB-Byte/FLYX-BBLB/releases" },
    ],
    sidebar: [
      {
        text: "开始",
        items: [
          { text: "基本概念", link: "/guide/concepts" },
          { text: "快速上手", link: "/guide/getting-started" },
          { text: "安装面板", link: "/guide/install" },
          { text: "安装 Agent", link: "/guide/agent" },
          { text: "服务器与自动探测", link: "/guide/servers" },
          { text: "升级", link: "/guide/upgrade" },
        ],
      },
      {
        text: "转发",
        items: [
          { text: "隧道与转发规则", link: "/guide/forward" },
          { text: "延迟与监控", link: "/guide/latency" },
          { text: "通知", link: "/guide/notify" },
          { text: "状态页", link: "/guide/status-page" },
          { text: "状态页主题开发", link: "/guide/status-theme-dev" },
        ],
      },
      {
        text: "运维",
        items: [
          { text: "备份与恢复", link: "/guide/backup" },
          { text: "PostgreSQL", link: "/guide/postgresql" },
          { text: "通行证密钥登录", link: "/guide/passkey" },
          { text: "GitHub 登录", link: "/guide/github-login" },
        ],
      },
      {
        text: "帮助",
        items: [
          { text: "常见问题", link: "/guide/faq" },
          { text: "更新日志", link: "/changelog" },
        ],
      },
    ],
    socialLinks: [
      { icon: "github", link: "https://github.com/BBLB-Byte/FLYX-BBLB" },
    ],
    search: { provider: "local" },
    outline: { level: [2, 3], label: "本页目录" },
    docFooter: { prev: "上一页", next: "下一页" },
    lastUpdated: { text: "最后更新" },
    returnToTopLabel: "回到顶部",
    sidebarMenuLabel: "菜单",
    darkModeSwitchLabel: "外观",
    footer: {
      message: "基于 GPLv3 发布 · 仅供学习研究使用",
    },
  },
});
