import axios from "axios";

import Network from "../network";
import { extractApiErrorMessage } from "../error-message";

import { getToken } from "@/utils/session";

// ---- public status page (no login) ----
export interface PublicStatusAvailability {
  h24: number | null;
  d30: number | null;
  days: Array<number | null>;
  down: Array<number | null>;
}

export interface PublicStatusNode {
  id: number;
  name: string;
  online: boolean;
  availability: PublicStatusAvailability;
  cpu?: number;
  mem?: number;
  disk?: number;
  load?: [number, number, number];
  speedUp?: number;
  speedDown?: number;
  uptime?: number;
  tcp?: number;
  udp?: number;
  /** Capacity, from agents that report it. */
  cores?: number;
  memUsed?: number;
  memTotal?: number;
  diskUsed?: number;
  diskTotal?: number;
  /** The admin's group ("" or absent = none) and the public note. */
  group?: string;
  note?: string;
  /** Price per cycle ("month", "quarter", "year", "6m", "2y"), when shown. */
  price?: number;
  currency?: string;
  cycle?: string;
  /** Monthly traffic quota and what counts against it, in bytes. */
  quota?: number;
  quotaUsed?: number;
  periodStart?: number;
  monthUp?: number;
  monthDown?: number;
  expiry?: string;
  /** 国家代码（HK、JP…）：管理员选的，否则按服务器地址识别；没有时不出现。 */
  region?: string;
  ping?: PublicStatusPing[];
  // From agents of 3.9.0 on.
  swap?: number;
  swapUsed?: number;
  swapTotal?: number;
  procs?: number;
  // Only while the admin shows system information.
  os?: string;
  arch?: string;
  virtualization?: string;
  cpuName?: string;
}

/** GET /public/status/history?node=&range= (node is PublicStatusNode.id). */
export type PublicStatusRange = "1h" | "6h" | "24h" | "7d";

export interface PublicStatusMetricPoint {
  t: number;
  cpu: number;
  mem: number;
  swap: number;
  disk: number;
  load: number;
  tcp: number;
  udp: number;
  procs: number;
  /** Absent while the page hides traffic. */
  netIn?: number;
  netOut?: number;
}

export interface PublicStatusMetricHistory {
  range: PublicStatusRange;
  bucketSec: number;
  points: PublicStatusMetricPoint[];
}

/** GET /public/status/ping-history?node=&range= */
export interface PublicStatusPingHistory {
  range: PublicStatusRange;
  bucketSec: number;
  points: Array<{
    name: string;
    samples: Array<{ t: number; ms: number | null; loss: number }>;
  }>;
}

export interface PublicStatusPing {
  name: string;
  /** Latest round, null when it failed. */
  ms: number | null;
  /** Average loss over the hour, percent. */
  loss: number;
  /** The hour's rounds, oldest first; -1 = failed. */
  samples: number[];
  /** Return route line ("CN2 GIA", "9929"…), once traced. */
  route?: string;
  /** A dual-stack node's IPv6 line, when it differs. */
  routeV6?: string;
}

export interface PublicStatus {
  title: string;
  timezone: string;
  generatedAt: number;
  days: string[];
  showTraffic: boolean;
  /** How the page groups servers: the admin's groups or regions. */
  groupBy?: "group" | "region";
  nodes: PublicStatusNode[];
  totals: {
    nodes: number;
    online: number;
    speedUp: number;
    speedDown: number;
    monthUp: number;
    monthDown: number;
    d30: number | null;
  };
}

export const getPublicStatus = () =>
  Network.get<PublicStatus>("/public/status");

// ---------------------------------------------------------------- status page themes

/** A status page theme as the panel lists it (theme.json plus state). */
export interface StatusTheme {
  name: string;
  short: string;
  description: string;
  version: string;
  author: string;
  url: string;
  flyxBblbApi: number;
  /** The settings form declared in theme.json, passed through unparsed. */
  config?: unknown;
  selected: boolean;
  builtin: boolean;
  preview: boolean;
}

export interface StatusThemeList {
  themes: StatusTheme[];
  apiVersion: number;
}

// Installing from GitHub downloads the package: allow for a slow link.
const THEME_FETCH_TIMEOUT = 150_000;

export const listStatusThemes = () =>
  Network.post<StatusThemeList>("/status-theme/list");
export const selectStatusTheme = (short: string) =>
  Network.post<null>("/status-theme/select", { short });
export const deleteStatusTheme = (short: string) =>
  Network.post<null>("/status-theme/delete", { short });
export const installStatusTheme = (url: string) =>
  Network.post<StatusTheme>(
    "/status-theme/install",
    { url },
    { timeout: THEME_FETCH_TIMEOUT },
  );
export const updateStatusTheme = (short: string) =>
  Network.post<{ updated: boolean; version: string; theme: StatusTheme }>(
    "/status-theme/update",
    { short },
    { timeout: THEME_FETCH_TIMEOUT },
  );

export const getStatusThemeConfig = (short: string) =>
  Network.post<{ theme: string; values: unknown }>("/status-theme/config/get", {
    short,
  });
export const saveStatusThemeConfig = (
  short: string,
  values: Record<string, unknown>,
) => Network.post<null>("/status-theme/config/save", { short, values });

/** Uploads a theme.tar.gz (multipart, so not through Network.post). */
export async function uploadStatusTheme(
  file: File,
): Promise<{ code: number; msg: string; data: StatusTheme | null }> {
  const form = new FormData();

  form.append("file", file);
  try {
    const res = await axios.post("/status-theme/upload", form, {
      timeout: THEME_FETCH_TIMEOUT,
      headers: { Authorization: getToken() ?? "" },
    });

    return res.data;
  } catch (error) {
    return { code: -1, msg: extractApiErrorMessage(error), data: null };
  }
}

/** A theme's thumbnail as an object URL (the endpoint needs the token). */
export async function fetchStatusThemePreview(
  short: string,
): Promise<string | null> {
  try {
    const res = await axios.get<Blob>("/status-theme/preview", {
      params: { short },
      responseType: "blob",
      timeout: 30_000,
      headers: { Authorization: getToken() ?? "" },
    });

    return res.data.type.startsWith("image/")
      ? URL.createObjectURL(res.data)
      : null;
  } catch {
    return null;
  }
}
