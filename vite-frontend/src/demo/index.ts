import type {
  AxiosAdapter,
  AxiosResponse,
  InternalAxiosRequestConfig,
} from "axios";

import axios from "axios";
import toast from "react-hot-toast";

import { t } from "@/i18n";

/**
 * The online demo (VITE_DEMO=true builds, published with the docs): the
 * panel runs without a backend. Every API call is answered in the browser
 * from responses recorded on a panel seeded with sample data
 * (fixtures.json); changes report success but are not kept.
 */
export const IS_DEMO = import.meta.env.VITE_DEMO === "true";

type Entry = {
  key: string;
  res: { code: number; msg: string; data?: unknown };
};
type Fixtures = {
  recordedAt: number;
  admin: Record<string, Entry[]>;
};

// The panel reads the role and expiry from the JWT payload; the demo's
// tokens carry them unsigned (nothing checks a signature here).
const demoToken = (sub: number, roleId: number, user: string) =>
  `demo.${btoa(JSON.stringify({ sub: String(sub), role_id: roleId, user, exp: 4102444800, iat: 1760000000 }))}.demo`;

const SESSION: Record<string, string> = {
  token: demoToken(1, 0, "admin_user"),
  role_id: "0",
  name: "admin_user",
  admin: "true",
};

/**
 * Writes report success without a stored result; the first word of the
 * last path segment tells them apart ("latest-results" is a read).
 */
const WRITE_WORDS = new Set(
  "create save update delete remove assign reset toggle import install control regenerate pause resume redeploy batch force run refresh split rollback test dismiss restore export reconcile clear login register finish begin verify".split(
    " ",
  ),
);
const isWrite = (segment: string) =>
  WRITE_WORDS.has(segment.split("-")[0]) || segment === "check-status";

/** Measurements: answered from the recorded lists, by id. */
const PROBES: Record<string, [list: string, field: string]> = {
  "node/latency/probe": ["node/list", "latency"],
};
const ALIASES: Record<string, string> = { "node/route/probe": "node/route" };

const canon = (body: unknown) => {
  if (body === undefined || body === null || body === "") return "";
  try {
    const value = typeof body === "string" ? JSON.parse(body) : body;

    return JSON.stringify(sortKeys(value));
  } catch {
    return String(body);
  }
};

function sortKeys(v: unknown): unknown {
  if (Array.isArray(v)) return v.map(sortKeys);
  if (v && typeof v === "object") {
    return Object.fromEntries(
      Object.keys(v as object)
        .sort()
        .map((k) => [k, sortKeys((v as Record<string, unknown>)[k])]),
    );
  }

  return v;
}

/**
 * Moves recorded times (last seen, expiry, chart windows) forward by the
 * time since the recording, so the demo always looks current.
 */
function shiftTimes(v: unknown, recordedAt: number, delta: number): unknown {
  if (typeof v === "number") {
    return v > 1.6e12 && Math.abs(v - recordedAt) < 400 * 86400000
      ? v + delta
      : v;
  }
  if (Array.isArray(v)) return v.map((x) => shiftTimes(x, recordedAt, delta));
  if (v && typeof v === "object") {
    return Object.fromEntries(
      Object.entries(v as object).map(([k, x]) => [
        k,
        shiftTimes(x, recordedAt, delta),
      ]),
    );
  }

  return v;
}

let fixtures: Fixtures | null = null;

// The check is inline so other builds drop the recording entirely.
const loadFixtures = async (): Promise<Fixtures> =>
  import.meta.env.VITE_DEMO === "true"
    ? ((await import("./fixtures.json")).default as Fixtures)
    : { recordedAt: 0, admin: {} };

/**
 * The latest release as the recording saw it. The demo's update hint reads
 * this instead of asking GitHub, so it matches the settings page (which
 * also answers from the recording).
 */
export async function demoLatestVersion(): Promise<string | null> {
  fixtures ??= await loadFixtures();
  const data = fixtures.admin["system/version"]?.[0]?.res.data as
    | { latestVersion?: string }
    | undefined;

  return data?.latestVersion || null;
}

let lastNotice = 0;

async function answer(config: InternalAxiosRequestConfig) {
  fixtures ??= await loadFixtures();
  const raw = (config.url ?? "").replace(/^https?:\/\/[^/]+/, "");
  const path = raw.replace(/^\/?(api\/v1\/)?/, "");
  let bare = path.split("?")[0];

  bare = ALIASES[bare] ?? bare;
  const key = canon(config.data);
  const book = fixtures.admin;
  const entries =
    book[path] ??
    book[bare] ??
    Object.entries(book).find(([p]) => p.split("?")[0] === bare)?.[1];
  const last = bare.split("/").pop() ?? "";
  const write = isWrite(last);
  const delta = Math.max(0, Date.now() - fixtures.recordedAt);

  if (bare === "tunnel/entry-failover/get") {
    return { code: 0, msg: "", data: { enabled: false }, ts: Date.now() };
  }

  if (bare === "node/update" || bare === "node/create") {
    let node: { trafficGuard?: boolean; trafficQuotaGb?: number } = {};

    try {
      node = JSON.parse(key || "{}");
    } catch {
      node = {};
    }

    if (node.trafficGuard && !((node.trafficQuotaGb ?? 0) > 0)) {
      return {
        code: -1,
        msg: t("开启超额自动暂停前请填写每月额度"),
        ts: Date.now(),
      };
    }
  }

  if (bare === "node/install") {
    const addr = "panel.demo.flyx-bblb.dev:6365";
    const secret = "demo8f2c4a9e1b7d3f6a0c5e2b8d4f1a";
    const makeDocker = (priv: boolean) =>
      `sh -c 'set -eu\nname=flyx-bblb-agent\ndata=/etc/flyx-bblb-agent\nimage=ghcr.io/bblb-byte/flyx-bblb-agent:latest\ndocker pull "$image"\ndocker rm -f "$name" 2>/dev/null || true\ndocker run -d --name "$name" --restart unless-stopped \\\n  --network host --cap-add NET_ADMIN${priv ? " --privileged" : ""} \\\n  -v "$data:/etc/flyx-bblb-agent" \\\n  -e FLYX_BBLB_AGENT_ADDR="${addr}" \\\n  -e FLYX_BBLB_AGENT_SECRET="${secret}" "$image"'`;
    const makeCompose = (priv: boolean) =>
      `mkdir -p /opt/docker/flyx-bblb-agent\ncat <<'EOF' > /opt/docker/flyx-bblb-agent/docker-compose.yaml\nservices:\n  flyx-bblb-agent:\n    image: ghcr.io/bblb-byte/flyx-bblb-agent:latest\n    container_name: flyx-bblb-agent\n    restart: unless-stopped\n    network_mode: host\n    cap_add:\n      - NET_ADMIN\n${priv ? "    privileged: true\n" : ""}    volumes:\n      - /etc/flyx-bblb-agent:/etc/flyx-bblb-agent\n    environment:\n      FLYX_BBLB_AGENT_ADDR: "${addr}"\n      FLYX_BBLB_AGENT_SECRET: "${secret}"\nEOF\nchmod 600 /opt/docker/flyx-bblb-agent/docker-compose.yaml\ndocker compose -f /opt/docker/flyx-bblb-agent/docker-compose.yaml up -d`;

    return {
      code: 0,
      msg: "操作成功",
      data: {
        script: `curl -L https://github.com/BBLB-Byte/FLYX-BBLB/releases/latest/download/install.sh -o ./install.sh && chmod +x ./install.sh && ./install.sh -a ${addr} -s ${secret}`,
        docker: makeDocker(false),
        dockerPrivileged: makeDocker(true),
        dockerCompose: makeCompose(false),
        dockerComposePrivileged: makeCompose(true),
      },
      ts: Date.now(),
    };
  }

  if (bare === "node/traffic/history") {
    let nodeId = 0;
    let range: "hour" | "day" | "month" = "hour";

    try {
      const parsed =
        typeof config.data === "string"
          ? JSON.parse(config.data)
          : (config.data as { nodeId?: number; range?: string } | undefined);

      if (parsed?.nodeId) nodeId = Number(parsed.nodeId);
      if (parsed?.range === "day" || parsed?.range === "month") {
        range = parsed.range;
      }
    } catch {
      // default values
    }

    const now = new Date();
    const scale = nodeId > 0 ? 0.35 + ((nodeId % 3) + 1) * 0.15 : 2.4;
    const count = range === "hour" ? 24 : range === "day" ? 30 : 12;
    const unitBytes =
      range === "hour"
        ? 450 * 1024 * 1024
        : range === "day"
          ? 8.5 * 1024 * 1024 * 1024
          : 180 * 1024 * 1024 * 1024;
    const points: Array<{ time: number; up: number; down: number }> = [];
    let totalUp = 0;
    let totalDown = 0;

    for (let i = count - 1; i >= 0; i--) {
      const d = new Date(now);

      if (range === "hour") {
        d.setMinutes(0, 0, 0);
        d.setHours(d.getHours() - i);
      } else if (range === "day") {
        d.setHours(0, 0, 0, 0);
        d.setDate(d.getDate() - i);
      } else {
        d.setDate(1);
        d.setHours(0, 0, 0, 0);
        d.setMonth(d.getMonth() - i);
      }
      const wave = 0.55 + 0.45 * Math.sin((i + nodeId + 1) * 0.9);
      const down = Math.round(unitBytes * scale * wave);
      const up = Math.round(down * (0.28 + 0.12 * Math.cos((i + 2) * 0.7)));

      totalDown += down;
      totalUp += up;
      points.push({ time: d.getTime(), up, down });
    }

    const periodStart = new Date(
      now.getFullYear(),
      now.getMonth(),
      1,
    ).getTime();

    return {
      code: 0,
      msg: "操作成功",
      data: {
        range,
        estimated: false,
        points,
        up: totalUp,
        down: totalDown,
        since: nodeId > 0 ? periodStart : 0,
      },
      ts: Date.now(),
    };
  }

  if (bare === "forward/overview") {
    type RecordedForward = {
      id: number;
      name?: string;
      status?: number;
      inFlow?: number;
      outFlow?: number;
      tunnelId?: number;
      tunnelName?: string;
      remoteAddr?: string;
      createdTime?: number;
    };
    const rows = (
      (book["forward/list"]?.[0]?.res.data ?? []) as RecordedForward[]
    ).map((forward) => ({
      id: forward.id,
      name: forward.name ?? "",
      tunnelId: forward.tunnelId ?? 0,
      tunnelName: forward.tunnelName ?? "",
      remoteAddr: forward.remoteAddr ?? "",
      status: forward.status ?? 0,
      inFlow: forward.inFlow ?? 0,
      outFlow: forward.outFlow ?? 0,
      createdTime: forward.createdTime ?? 0,
    }));

    return {
      code: 0,
      msg: "操作成功",
      data: {
        totalCount: rows.length,
        activeCount: rows.filter((row) => row.status === 1).length,
        pausedCount: rows.filter((row) => row.status !== 1).length,
        totalInFlow: rows.reduce((sum, row) => sum + row.inFlow, 0),
        totalOutFlow: rows.reduce((sum, row) => sum + row.outFlow, 0),
        topForwards: [...rows]
          .filter((row) => row.inFlow + row.outFlow > 0)
          .sort(
            (a, b) =>
              b.inFlow + b.outFlow - (a.inFlow + a.outFlow) || a.id - b.id,
          )
          .slice(0, 6),
        recentForwards: [...rows]
          .sort((a, b) => b.createdTime - a.createdTime || b.id - a.id)
          .slice(0, 8),
        pausedForwards: rows.filter((row) => row.status !== 1).slice(0, 8),
      },
      ts: Date.now(),
    };
  }

  if (PROBES[bare]) {
    const [list, field] = PROBES[bare];
    const ids: number[] = JSON.parse(String(config.data || "{}")).ids ?? [];
    const items = (book[list]?.[0]?.res.data ?? []) as Array<
      Record<string, unknown>
    >;
    const data = Object.fromEntries(
      items
        .filter((i) => ids.length === 0 || ids.includes(Number(i.id)))
        .filter((i) => i[field])
        .map((i) => [String(i.id), i[field]]),
    );

    await new Promise((r) => setTimeout(r, 600));

    return shiftTimes(
      { code: 0, msg: "操作成功", data },
      fixtures.recordedAt,
      delta,
    );
  }
  if (bare === "dashboard/overview") {
    const nodes = (book["node/list"]?.[0]?.res.data ?? []) as Array<
      Record<string, unknown>
    >;
    const tunnels = (book["tunnel/list"]?.[0]?.res.data ?? []) as Array<{
      status?: number;
    }>;
    const num = (v: unknown) => (typeof v === "number" ? v : 0);
    const str = (v: unknown) => (typeof v === "string" ? v : "");
    const latencyOf = (node: Record<string, unknown>) => {
      const probe = node.latency as
        | {
            ok?: boolean;
            skipped?: boolean;
            latencyMs?: number;
            points?: Array<{
              ok?: boolean;
              pinned?: boolean;
              latencyMs?: number;
            }>;
          }
        | undefined;

      if (!probe || probe.skipped) return undefined;
      if (!probe.points?.length) {
        return probe.ok && typeof probe.latencyMs === "number"
          ? probe.latencyMs
          : undefined;
      }
      const ok = probe.points.filter(
        (p) => p.ok && typeof p.latencyMs === "number" && p.latencyMs > 0,
      );

      return (ok.find((p) => p.pinned) ?? ok[0])?.latencyMs;
    };
    const servers = nodes.map((node) => ({
      id: num(node.id),
      name: str(node.name),
      status: num(node.status),
      serverIpV4: str(node.serverIpV4),
      serverIpV6: str(node.serverIpV6),
      serverHost: str(node.serverHost),
      forwardMode: str(node.forwardMode) || "agent",
      trafficResetDay: num(node.trafficResetDay),
      expiryTime:
        typeof node.expiryTime === "number" ? node.expiryTime : undefined,
      expiryReminderDismissed: num(node.expiryReminderDismissed),
      region: str(node.region),
      regionDetected: str(node.regionDetected),
      latencyMs: latencyOf(node),
    }));

    return {
      code: 0,
      msg: "操作成功",
      data: {
        serverTotal: servers.length,
        serverOnline: servers.filter((s) => s.status === 1).length,
        tunnelTotal: tunnels.length,
        tunnelActive: tunnels.filter((t) => t.status !== 0).length,
        servers,
      },
      ts: Date.now(),
    };
  }

  if (bare === "system/job-status/list") {
    const now = Date.now();
    const job = (
      name: string,
      durationMs: number,
      failures = 0,
      lastError = "",
    ) => ({
      name,
      lastRunTime: now - 4000,
      lastSuccessTime: failures > 0 ? now - 65000 : now - 4000,
      lastDurationMs: durationMs,
      consecutiveFailures: failures,
      lastError,
      updatedTime: now - 4000,
    });

    return {
      code: 0,
      msg: "操作成功",
      data: {
        total: 6,
        items: [
          job("forward_cleanup", 18),
          job("traffic_guard", 7),
          job("reach_probe", 142),
          job("node_reconnect_probe", 9),
          job("gist_backup", 0),
          job("nftables_traffic", 35),
        ],
      },
      ts: now,
    };
  }

  if (bare === "forward/list" && entries?.length) {
    const hit = entries.find((e) => e.key === key) ?? entries[0];
    const cloned = shiftTimes(
      structuredClone(hit.res),
      fixtures.recordedAt,
      delta,
    ) as { data?: unknown };
    const nodes = (book["node/list"]?.[0]?.res.data ?? []) as Array<{
      id: number;
      name?: string;
    }>;
    const nodeNames = new Map(nodes.map((n) => [Number(n.id), n.name ?? ""]));
    const tunnels = (book["tunnel/list"]?.[0]?.res.data ?? []) as Array<{
      id: number;
      inNodeId?: Array<{ nodeId?: number }> | { nodeId?: number };
    }>;
    const entryNodes = new Map<number, number[]>();

    for (const tunnel of tunnels) {
      const list = Array.isArray(tunnel.inNodeId)
        ? tunnel.inNodeId
        : tunnel.inNodeId
          ? [tunnel.inNodeId]
          : [];

      entryNodes.set(
        Number(tunnel.id),
        list.map((x) => Number(x.nodeId)).filter((x) => x > 0),
      );
    }

    if (Array.isArray(cloned.data)) {
      // The recorded response predates per-entry deploy status: show a
      // plausible synced state for every demo entry node.
      const now = Date.now();

      for (const row of cloned.data as Array<Record<string, unknown>>) {
        const ids = entryNodes.get(Number(row.tunnelId)) ?? [];

        row.deployStatus = ids.map((nodeId) => ({
          nodeId,
          nodeName: nodeNames.get(nodeId) ?? `#${nodeId}`,
          state: "ok",
          lastAttemptTime: now,
          lastSuccessTime: now,
          lastError: "",
          pendingReason: "",
          retryCount: 0,
          updatedTime: now,
        }));
      }
    }

    return cloned;
  }
  if (entries?.length && !write) {
    const hit = entries.find((e) => e.key === key) ?? entries[0];
    const cloned = structuredClone(hit.res);

    return shiftTimes(cloned, fixtures.recordedAt, delta);
  }
  if (write) {
    if (Date.now() - lastNotice > 4000) {
      lastNotice = Date.now();
      toast(t("演示站不会保存修改，刷新后还原"), {
        icon: "ℹ️",
        id: "demo-write",
      });
    }
    let echo: unknown = null;

    if (/^(save|create|update)$/.test(last)) {
      try {
        const body =
          typeof config.data === "string"
            ? JSON.parse(config.data)
            : config.data;

        echo = { id: Date.now() % 100000, ...body };
      } catch {
        echo = null;
      }
    }

    return { code: 0, msg: "操作成功", data: echo, ts: Date.now() };
  }

  // Not recorded: an empty answer most pages render as "nothing yet". The
  // CI check (scripts/demo/check.mjs) fails on this warning, so new pages
  // get recorded (scripts/demo/README.md).
  // eslint-disable-next-line no-console
  console.warn(`[demo] not recorded: ${bare}`);

  return { code: 0, msg: "操作成功", data: [], ts: Date.now() };
}

const demoAdapter: AxiosAdapter = async (config) => {
  const data = await answer(config);

  return {
    data,
    status: 200,
    statusText: "OK",
    headers: {},
    config,
    request: {},
  } as AxiosResponse;
};

/** Answers the API in the browser and signs in as the demo admin. */
export function installDemo() {
  axios.defaults.adapter = demoAdapter;
  if (!localStorage.getItem("token")?.startsWith("demo")) {
    for (const [k, v] of Object.entries(SESSION)) {
      localStorage.setItem(k, v);
    }
  }
}

/**
 * The node page and monitoring get live metrics over a WebSocket; the demo
 * plays plausible ones for the demo nodes instead.
 */
export function startDemoRealtime(
  onMessage: (m: Record<string, unknown>) => void,
) {
  let stopped = false;
  let timer = 0;
  const totals: Record<number, [number, number]> = {};

  void (async () => {
    fixtures ??= await loadFixtures();
    const nodes = (fixtures.admin["node/list"]?.[0]?.res.data ?? []) as Array<{
      id: number;
    }>;
    const tick = () => {
      if (stopped) return;
      const t = Date.now() / 1000;

      for (const n of nodes) {
        const wave = 0.5 + 0.5 * Math.sin(t / 40 + n.id);
        const inSpeed = Math.round(
          (8 + 40 * wave + 6 * Math.random()) * 131072,
        );
        const outSpeed = Math.round(inSpeed * (0.9 + 0.2 * Math.random()));
        const [inTotal, outTotal] = totals[n.id] ?? [
          n.id * 7.3e11,
          n.id * 6.9e11,
        ];

        totals[n.id] = [inTotal + inSpeed * 3, outTotal + outSpeed * 3];
        onMessage({ id: n.id, type: "status", data: 1 });
        onMessage({
          id: n.id,
          type: "metric",
          data: {
            cpuUsage: Math.round((6 + 30 * wave + 5 * Math.random()) * 10) / 10,
            memoryUsage: Math.round((32 + 12 * wave) * 10) / 10,
            diskUsage: 23.5,
            netInBytes: totals[n.id][0],
            netOutBytes: totals[n.id][1],
            netInSpeed: inSpeed,
            netOutSpeed: outSpeed,
            load1: Math.round((0.2 + 1.2 * wave) * 100) / 100,
            load5: Math.round((0.3 + wave) * 100) / 100,
            load15: Math.round((0.4 + 0.8 * wave) * 100) / 100,
            tcpConns: Math.round(120 + 500 * wave),
            udpConns: Math.round(12 + 50 * wave),
            uptime: 86400 * 21 + Math.round(t % 86400),
          },
        });
      }
      timer = window.setTimeout(tick, 3000);
    };

    tick();
  })();

  return () => {
    stopped = true;
    window.clearTimeout(timer);
  };
}
