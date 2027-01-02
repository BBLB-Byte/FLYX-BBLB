import type {
  NodeApiItem,
  NodeMutationPayload,
  NodeReleaseApiItem,
} from "../types";
import type { ReleaseChannel } from "./common";
import type { SubTraffic, SubTrafficRange } from "./monitoring";

import Network from "../network";

// 节点CRUD操作 - 全部使用POST请求
export const createNode = (data: NodeMutationPayload) =>
  Network.post("/node/create", data);
export const getNodeList = () => Network.post<NodeApiItem[]>("/node/list");
/** Each node's traffic in its current period (from its reset day, panel time zone), corrected: id → [in, out]. */
export const getNodeMonthTraffic = () =>
  Network.post<Record<string, [number, number]>>("/node/traffic/month", {
    tzOffset: -new Date().getTimezoneOffset(),
  });
/** Historical traffic (hour/day/month) for one server (nodeId > 0) or all servers (nodeId = 0). */
export const getNodeTrafficHistory = (nodeId: number, range: SubTrafficRange) =>
  Network.post<SubTraffic>("/node/traffic/history", {
    nodeId,
    range,
    tzOffset: -new Date().getTimezoneOffset(),
  });
export const getDashboardNodeExpiryList = () =>
  Network.post<NodeApiItem[]>("/node/list", {});
/** Only a server's price and renewal (the 价格与到期 dialog). */
export const updateNodeBilling = (data: {
  id: number;
  price: number;
  currency: string;
  renewalCycle: string;
  expiryTime: number;
}) => Network.post("/node/billing", data);
export const updateNode = (data: NodeMutationPayload) =>
  Network.post("/node/update", data);
/** Outcome of uninstalling the agent while deleting a server. */
export type NodeUninstallOutcome = "done" | "pending" | "unsupported";
export interface NodeDeleteResult {
  uninstall?: NodeUninstallOutcome;
  warnings?: string[];
}
export interface NodeBatchDeleteResult {
  deleted: number;
  failed: number;
  uninstalled: number;
  pending: number;
  unsupported: number;
  warnings?: string[];
}
/** `uninstall` also removes the agent and what it installed on the server. */
export const deleteNode = (id: number, uninstall = false) =>
  Network.post<NodeDeleteResult>("/node/delete", { id, uninstall });
export interface NodeInstallCommands {
  script: string;
  docker: string;
  dockerPrivileged: string;
  dockerCompose: string;
  dockerComposePrivileged: string;
}
export const getNodeInstallCommands = (
  id: number,
  channel: ReleaseChannel = "stable",
) =>
  Network.post<NodeInstallCommands>("/node/install", {
    id,
    channel,
    mode: "all",
  });
export const updateNodeOrder = (data: {
  nodes: Array<{ id: number; inx: number }>;
}) => Network.post("/node/update-order", data);
export const dismissNodeExpiryReminder = (id: number) =>
  Network.post("/node/dismiss-expiry-reminder", { id });
export const checkNodeStatus = (nodeId?: number) => {
  const params = nodeId ? { nodeId } : {};

  return Network.post("/node/check-status", params);
};

export const upgradeNode = (
  id: number,
  version?: string,
  channel: ReleaseChannel = "stable",
) =>
  Network.post(
    "/node/upgrade",
    { id, version: version || "", channel },
    { timeout: 5 * 60 * 1000 },
  );
export const batchUpgradeNodes = (
  ids: number[],
  version?: string,
  channel: ReleaseChannel = "stable",
) =>
  Network.post(
    "/node/batch-upgrade",
    { ids, version: version || "", channel },
    { timeout: 15 * 60 * 1000 },
  );
export const getNodeReleases = (channel: ReleaseChannel = "stable") =>
  Network.post<NodeReleaseApiItem[]>("/node/releases", { channel });
export const rollbackNode = (id: number) =>
  Network.post("/node/rollback", { id });

export interface NodeTuneSetting {
  key: string;
  current: string;
  target: string;
  supported: boolean;
  /** Already meets the recommendation (limits are only ever raised). */
  ok: boolean;
}
export interface NodeTuneGroup {
  id: string;
  name: string;
  desc: string;
  applied: boolean;
  settings: NodeTuneSetting[];
}
/** The line the buffers are sized for. */
export interface NodeTuneLine {
  bandwidthMbps: number;
  rttMs: number;
}
export interface NodeTuneSizes {
  ramMb: number;
  bdp: number;
  bufMax: number;
  bufDefault: number;
  /** Why bufMax has its value (2×BDP, memory cap or the 4 MB floor). */
  bufReason: string;
  tcpMem: string;
}
export interface NodeTuneStatus {
  automatic?: boolean;
  detection?: {
    bandwidthMbps: number;
    bandwidthSource: string;
    rttSource: string;
    interface: string;
    peer: string;
    port: number;
    family: string;
    measuredAt: number;
    applied: boolean;
    before?: NodeTuneSample;
    single?: NodeTuneSample;
    parallel?: NodeTuneSample;
    shapeMbps: number;
    deepSummary?: string;
    estimatedGB: number;
    warnings?: string[];
  };
  job?: {
    id: string;
    mode: "auto" | "deep" | "restore";
    state: "running" | "succeeded" | "failed" | "cancelled";
    stage: string;
    percent: number;
    message: string;
    startedAt: number;
    finishedAt?: number;
    logs?: string;
  };
  /** Missing from agents before line-based sizing. */
  params?: NodeTuneLine;
  sizes?: NodeTuneSizes;
  kernel: string;
  congestion: string;
  available: string;
  hasBackup: boolean;
  groups: NodeTuneGroup[];
  warnings?: string[];
}
export interface NodeTuneSample {
  mbps: number;
  retransmits: number;
  lossPercent: number;
}
export type NodeTuneAction =
  | "status"
  | "auto"
  | "deep"
  | "cancel"
  | "restoreAuto"
  | "restore";
/** Long operations run on the agent; status requests remain short. */
export const nodeTune = (
  id: number,
  action: NodeTuneAction,
  options: { maxTrafficGB?: number } = {},
) =>
  Network.post<NodeTuneStatus>(
    "/node/tune",
    { id, action, ...options },
    { timeout: 40 * 1000 },
  );
export const testNodeNftables = (nodeId: number) =>
  Network.post("/node/nftables/test", { nodeId });
export const reconcileNodeNftables = (nodeId: number) =>
  Network.post("/node/nftables/reconcile", { nodeId });
export const clearNodeNftables = (nodeId: number) =>
  Network.post("/node/nftables/clear", { nodeId });

export const batchDeleteNodes = (ids: number[], uninstall = false) =>
  Network.post<NodeBatchDeleteResult>("/node/batch-delete", { ids, uninstall });
