import type { BrandAssetKind } from "@/utils/brand-asset";

import {
  Activity,
  Archive,
  Bell,
  Gauge,
  Palette,
  RefreshCw,
  Server,
  Settings2,
  Shield,
} from "lucide-react";

import { LATENCY_TARGETS_KEY } from "@/pages/config/latency-card";
import { githubCallbackUrl } from "@/utils/github-login";
import {
  DEFAULT_TUNNEL_QUALITY_INTERVAL_SEC,
  TUNNEL_QUALITY_INTERVAL_CONFIG_KEY,
} from "@/config/tunnel-quality";
export interface ConfigItem {
  key: string;
  label: string;
  placeholder?: string;
  description?: string;
  type: "input" | "switch" | "select" | "bg_image";
  options?: { label: string; value: string; description?: string }[];
  dependsOn?: string; // 依赖的配置项key
  dependsValue?: string; // 依赖的配置项值
}

export type BgImageKey =
  | "app_bg_image"
  | "app_bg_image_light"
  | "app_bg_image_dark";

export const BRAND_PREVIEW_KEYS = ["app_logo", "app_favicon"] as const;

export type BrandPreviewKey = (typeof BRAND_PREVIEW_KEYS)[number];

export const isBrandPreviewKey = (key: string): key is BrandPreviewKey =>
  BRAND_PREVIEW_KEYS.includes(key as BrandPreviewKey);

export const BRAND_FILE_ACCEPT =
  "image/png,image/jpeg,image/webp,image/svg+xml";

export const toBrandAssetKind = (key: BrandPreviewKey): BrandAssetKind => {
  return key === "app_logo" ? "logo" : "favicon";
};

// 网站配置项定义
export const CONFIG_ITEMS: ConfigItem[] = [
  {
    key: "app_bg_image",
    label: "背景壁纸",
    description: "亮色、暗色可各设一张，没设的用默认背景；保存后随外观模式切换",
    type: "bg_image",
  },
  {
    key: "ip",
    label: "面板后端地址",
    placeholder: "请输入面板后端IP:PORT",
    description:
      "服务器连接面板用，格式 ip:port 或 域名:port；可套 CDN / HTTPS，通讯已加密",
    type: "input",
  },

  {
    key: "app_name",
    label: "应用名称",
    placeholder: "请输入应用名称",
    description: "显示在浏览器标签页和导航栏",
    type: "input",
  },
  {
    key: "app_logo",
    label: "导航栏图标",
    description: "页面左上角的图标，建议方形图片，自动转为 96×96 PNG",
    type: "input",
  },
  {
    key: "app_favicon",
    label: "浏览器标签图标",
    description: "浏览器标签页上的小图标，建议方形图片，自动转为 64×64 PNG",
    type: "input",
  },
  {
    key: "hide_footer_brand",
    label: "隐藏底部 FLYX-BBLB 版权",
    description: "开启后页面底部不再显示 Powered by FLYX-BBLB",
    type: "switch",
  },
  {
    key: "forward_compact_mode",
    label: "规则页面精简模式",
    description: "规则列表使用更紧凑的显示样式",
    type: "switch",
  },
  {
    key: "monitor_tunnel_quality_enabled",
    label: "实时隧道质量检测",
    description: "关闭后前端停止自动刷新，后端停止探测",
    type: "switch",
  },
  {
    key: TUNNEL_QUALITY_INTERVAL_CONFIG_KEY,
    label: "隧道质量探测间隔",
    placeholder: String(DEFAULT_TUNNEL_QUALITY_INTERVAL_SEC),
    description: "多久探测一次，1–3600 秒，默认 1 秒",
    type: "input",
    dependsOn: "monitor_tunnel_quality_enabled",
    dependsValue: "true",
  },
  {
    key: "monitor_retention_days",
    label: "监控数据保留天数",
    placeholder: "7",
    description: "服务器指标、隧道流量、服务监控和隧道质量历史，默认 7 天",
    type: "input",
  },
  {
    key: "captcha_enabled",
    label: "启用验证码",
    description: "登录时需要通过 Cloudflare Turnstile 验证",
    type: "switch",
  },
  {
    key: "cloudflare_site_key",
    label: "Turnstile 站点密钥（Site Key）",
    placeholder: "请输入站点密钥",
    description: "在 Cloudflare Turnstile 后台获取",
    type: "input",
    dependsOn: "captcha_enabled",
    dependsValue: "true",
  },
  {
    key: "cloudflare_secret_key",
    label: "Turnstile 私钥（Secret Key）",
    placeholder: "请输入私钥",
    description: "与站点密钥成对使用",
    type: "input",
    dependsOn: "captcha_enabled",
    dependsValue: "true",
  },
  {
    key: "github_login_enabled",
    label: "启用 GitHub 登录",
    description:
      "在个人资料页绑定 GitHub 账号后，可在登录页用 GitHub 登录；没绑定过的 GitHub 账号无法登录",
    type: "switch",
  },
  {
    key: "github_oauth_client_id",
    label: "GitHub OAuth App Client ID",
    placeholder: "Ov23li...",
    description: `在 GitHub → Settings → Developer settings → OAuth Apps 新建，Authorization callback URL 只填这一个：${githubCallbackUrl()}`,
    type: "input",
    dependsOn: "github_login_enabled",
    dependsValue: "true",
  },
  {
    key: "github_oauth_secret",
    label: "GitHub OAuth App Client Secret",
    placeholder: "请输入 Client Secret",
    description: "与 Client ID 成对使用，只有管理员可见",
    type: "input",
    dependsOn: "github_login_enabled",
    dependsValue: "true",
  },
  {
    key: "admin_password_login_disabled",
    label: "禁止密码登录",
    description:
      "登录页不再显示账号密码，只能用 GitHub 或通行证密钥登录，密码泄露也进不来。需先在个人资料页绑定 GitHub。被锁在外面时，在面板服务器执行 docker compose exec backend /app/paneld enable-password-login 重新开启",
    type: "switch",
    dependsOn: "github_login_enabled",
    dependsValue: "true",
  },
  {
    key: "github_proxy_enabled",
    label: "开启 GitHub 加速",
    description:
      "服务器安装、升级和 Agent 下载经代理，适合 GitHub 访问受限的地区",
    type: "switch",
  },
  {
    key: "github_proxy_url",
    label: "加速地址",
    placeholder: "https://gcode.hostcentral.cc",
    description:
      "GitHub 下载加速代理地址。服务器在国内、面板在海外时选「面板中转」：服务器经面板下载，面板会缓存文件",
    type: "input",
    dependsOn: "github_proxy_enabled",
    dependsValue: "true",
  },
];

export const BACKUP_TYPE_OPTIONS = [
  { value: "users", label: "管理员账号", importedKey: "usersImported" },
  { value: "nodes", label: "服务器", importedKey: "nodesImported" },
  { value: "tunnels", label: "隧道", importedKey: "tunnelsImported" },
  { value: "forwards", label: "规则", importedKey: "forwardsImported" },
  { value: "configs", label: "系统配置", importedKey: "configsImported" },
] as const;

export const BACKUP_TYPE_VALUES = BACKUP_TYPE_OPTIONS.map(
  (option) => option.value,
);

// 初始化时从缓存读取配置，避免闪烁
export const getInitialConfigs = (): Record<string, string> => {
  if (typeof window === "undefined") return {};

  const configKeys = [
    "app_name",
    "captcha_enabled",
    "cloudflare_site_key",
    "cloudflare_secret_key",
    "github_login_enabled",
    "github_oauth_client_id",
    "forward_compact_mode",
    "monitor_tunnel_quality_enabled",
    TUNNEL_QUALITY_INTERVAL_CONFIG_KEY,
    "monitor_retention_days",
    "ip",

    "app_logo",
    "app_favicon",
    "app_bg_image",
    "app_bg_image_light",
    "app_bg_image_dark",
    "github_proxy_enabled",
    "github_proxy_url",

    "hide_footer_brand",
  ];
  const initialConfigs: Record<string, string> = {};

  try {
    configKeys.forEach((key) => {
      const cachedValue = localStorage.getItem("vite_config_" + key);

      if (cachedValue) {
        initialConfigs[key] = cachedValue;
      }
    });
  } catch {}

  return initialConfigs;
};

export type SectionKey =
  | "basic"
  | "appearance"
  | "security"
  | "network"
  | "latency"
  | "notify"
  | "statuspage"
  | "backup"
  | "system";

// The groups in page order: desktop tabs, the phone's list.
export const SECTIONS: Array<[SectionKey, string]> = [
  ["basic", "基本"],
  ["appearance", "外观"],
  ["security", "安全与登录"],
  ["network", "服务器与监控"],
  ["latency", "延迟测试点"],
  ["notify", "通知"],
  ["statuspage", "状态页"],
  ["backup", "备份与恢复"],
  ["system", "系统与升级"],
];

export const SECTION_ICONS: Record<SectionKey, React.ReactNode> = {
  basic: <Settings2 />,
  appearance: <Palette />,
  security: <Shield />,
  network: <Server />,
  latency: <Gauge />,
  notify: <Bell />,
  statuspage: <Activity />,
  backup: <Archive />,
  system: <RefreshCw />,
};

export const isSectionKey = (v: string | null): v is SectionKey =>
  SECTIONS.some(([key]) => key === v);

// Settings the search finds besides CONFIG_ITEMS: the fields of the groups
// drawn by their own components, by the label they show.
export const SEARCH_EXTRA: Array<[SectionKey, string, string?]> = [
  ["appearance", "主题", "配色、浅色 / 深色"],
  ["latency", "预设测试点", "名称、地址、端口"],
  ["latency", "延迟阈值"],
  ["latency", "丢包阈值"],
  ["notify", "启用通知"],
  ["notify", "Telegram", "机器人令牌、会话 ID"],
  ["notify", "机器人令牌（Bot Token）"],
  ["notify", "会话 ID（Chat ID）"],
  ["notify", "Webhook", "Webhook 地址"],
  ["notify", "通知哪些事件（全局默认）"],
  ["notify", "每日汇总发送时间"],
  ["statuspage", "状态页", "开启公开状态页"],
  ["statuspage", "标题"],
  ["statuspage", "显示哪些服务器"],
  ["statuspage", "显示价格", "价格和付款周期"],
  ["statuspage", "分组方式", "按分组或按地区"],
  ["statuspage", "主题", "状态页主题"],
  ["backup", "导出数据", "JSON 备份"],
  ["backup", "导入数据"],
  ["backup", "数据库占用"],
  ["backup", "上传到 GitHub Gist", "自动上传、加密密码"],
  ["system", "面板自升级", "检查更新、立即升级"],
  ["system", "目标版本", "更新通道"],
];

// 每个分组包含的配置项，用于判断分组是否有未保存的修改
export const SECTION_CONFIG_KEYS: Partial<Record<SectionKey, string[]>> = {
  latency: [LATENCY_TARGETS_KEY],
  basic: ["app_name", "ip", "app_logo", "app_favicon", "hide_footer_brand"],
  appearance: [
    "app_bg_image",
    "app_bg_image_light",
    "app_bg_image_dark",
    "forward_compact_mode",
  ],
  security: [
    "captcha_enabled",
    "cloudflare_site_key",
    "cloudflare_secret_key",
    "github_login_enabled",
    "github_oauth_client_id",
    "github_oauth_secret",
    "admin_password_login_disabled",
  ],
  network: [
    "monitor_tunnel_quality_enabled",
    TUNNEL_QUALITY_INTERVAL_CONFIG_KEY,
    "monitor_retention_days",
    "github_proxy_enabled",
    "github_proxy_url",
  ],
};

export const describeBackground = (value?: string) => {
  if (!value || value === "wallpaper") return "默认纯色背景";
  if (value === "theme") return "自适应纯色";
  if (/^(https?:|data:|\/|blob:)/.test(value)) return "自定义图片";

  return `纯色 ${value}`;
};

export const DEFAULT_GITHUB_PROXY = "https://gcode.hostcentral.cc";

/**
 * The panel's GitHub mirror as nodes reach it: 面板后端地址 (what nodes connect
 * to) plus /api/v1/open_api/gh. Without a scheme, port 443 or a page opened
 * over HTTPS on the same address means https.
 */
export function panelMirrorURL(ip: string): string {
  const raw = ip.trim().replace(/\/+$/, "");

  if (!raw) return "";
  if (/^https?:\/\//i.test(raw)) return `${raw}/api/v1/open_api/gh`;
  const port = raw.match(/:(\d+)$/)?.[1];
  const pageHTTPS = window.location.protocol === "https:";
  const https =
    port === "443" ||
    (port !== "80" && pageHTTPS && raw === window.location.host) ||
    (!port && pageHTTPS);

  return `${https ? "https" : "http"}://${raw}/api/v1/open_api/gh`;
}
