import type { NodeNotifyEvents } from "@/utils/notification-events";

export interface NodeApiItem {
  trafficGuard?: boolean;
  trafficPaused?: boolean;
  trafficGuardError?: string;
  extraIPs?: string;
  id: number;
  name: string;
  status: number;
  port?: string;
  forwardMode?: "agent" | "nftables";
  sshConfig?: NodeSshConfigApiItem | null;
  inx?: number;
  notifyEvents?: NodeNotifyEvents;
  /** Why the agent cannot use nftables (no permission, not installed). */
  nftError?: string;
  remark?: string;
  expiryTime?: number;
  renewalCycle?: string;
  region?: string;
  regionDetected?: string;
  expiryReminderDismissed?: number;
  syncError?: string;
  [key: string]: unknown;
}

export interface TunnelApiItem {
  id: number;
  name: string;
  type: number;
  status: number;
  forwardMode?: "agent" | "nftables";
  flow?: number;
  trafficRatio?: number;
  inIp?: string;
  ipPreference?: string;
  probeTargetHost?: string;
  probeTargetPort?: number;
  engine?: string;
  inNodeId?: TunnelChainNodePayload[];
  outNodeId?: TunnelChainNodePayload[];
  chainNodes?: TunnelChainNodePayload[][];
  entryNodeId: number;
  exitNodeId: number;
  inx?: number;
  [key: string]: unknown;
}

// Per-entry deploy outcome of a forward rule (one row per entry server).
export type ForwardDeployState = "ok" | "failed" | "pending";

export interface ForwardDeployStatusApiItem {
  nodeId: number;
  nodeName?: string;
  state?: ForwardDeployState | string;
  lastAttemptTime?: number;
  lastSuccessTime?: number;
  lastError?: string;
  pendingReason?: string;
  retryCount?: number;
  updatedTime?: number;
}

export interface ForwardApiItem {
  id: number;
  name: string;
  status: number;
  forwardMode?: "agent" | "nftables";
  tunnelName?: string;
  tunnelTrafficRatio?: number;
  inIp?: string;
  inPort?: number;
  remoteAddr?: string;
  inFlow?: number;
  outFlow?: number;
  userId?: number;
  tunnelId?: number;
  speedId?: number | null;
  ipMaxConn?: number;
  ipSpeedId?: number | null;
  ipSpeedLimitName?: string;
  maxConn?: number;
  proxyProtocol?: number;
  proxyProtocolReceive?: number;
  proxyProtocolSend?: number;
  updatedTime?: number;
  inx?: number;
  deployStatus?: ForwardDeployStatusApiItem[];
  [key: string]: unknown;
}

/** Compact server row returned by the dashboard overview endpoint. */
export interface DashboardServerApiItem {
  id: number;
  name: string;
  status: number;
  serverIpV4?: string;
  serverIpV6?: string;
  serverHost?: string;
  forwardMode?: string;
  trafficResetDay?: number;
  expiryTime?: number;
  expiryReminderDismissed?: number;
  region?: string;
  regionDetected?: string;
  latencyMs?: number;
}

export interface DashboardOverviewApiData {
  serverTotal: number;
  serverOnline: number;
  tunnelTotal: number;
  tunnelActive: number;
  servers: DashboardServerApiItem[];
}

export interface TunnelDiagnosisApiItem {
  success: boolean;
  description: string;
  nodeName: string;
  nodeId: string;
  targetIp: string;
  targetPort?: number;
  message?: string;
  averageTime?: number;
  packetLoss?: number;
  fromChainType?: number;
  fromInx?: number;
  toChainType?: number;
  toInx?: number;
  [key: string]: unknown;
}

export interface TunnelDiagnosisApiData {
  tunnelName: string;
  tunnelType: string;
  timestamp: number;
  results: TunnelDiagnosisApiItem[];
}

export interface ForwardDiagnosisApiData {
  forwardName: string;
  timestamp: number;
  results: TunnelDiagnosisApiItem[];
}

export interface NodeReleaseApiItem {
  version: string;
  name: string;
  publishedAt: string;
  prerelease: boolean;
  channel: "stable" | "dev";
}

export interface SystemUpgradeReleaseApiItem {
  version: string;
  name: string;
  publishedAt: string;
  prerelease: boolean;
  channel: "stable" | "dev";
}

export interface BatchOperationResult {
  successCount: number;
  failCount: number;
  failures?: BatchOperationFailure[];
  [key: string]: unknown;
}

export interface BatchOperationFailure {
  id?: number;
  name?: string;
  reason?: string;
  [key: string]: unknown;
}

export interface TunnelDeletePreviewForwardApiItem {
  id: number;
  name: string;
  userId: number;
  userName: string;
  inPort: number;
  [key: string]: unknown;
}

export interface TunnelDeletePreviewApiData {
  tunnelId: number;
  tunnelName: string;
  forwardCount: number;
  sampleForwards: TunnelDeletePreviewForwardApiItem[];
  [key: string]: unknown;
}

export interface TunnelBatchDeletePreviewApiData {
  tunnelCount: number;
  totalForwardCount: number;
  items: TunnelDeletePreviewApiData[];
  [key: string]: unknown;
}

export interface TunnelDeleteWithForwardsApiData {
  forwardCount: number;
  migratedCount: number;
  deletedForwardCount: number;
  portAdjustedCount: number;
  warnings?: string[];
  [key: string]: unknown;
}

export interface TunnelBatchDeleteWithForwardsApiData {
  successCount: number;
  failCount: number;
  failures?: BatchOperationFailure[];
  deletedForwardCount: number;
  migratedCount: number;
  portAdjustedCount: number;
  warnings?: string[];
  [key: string]: unknown;
}

export interface NodeMutationPayload {
  id?: number | null;
  name?: string;
  status?: number;
  forwardMode?: "agent" | "nftables";
  sshConfig?: NodeSshConfigMutationPayload | null;
  inx?: number;
  notifyEvents?: NodeNotifyEvents | null;
  remark?: string;
  expiryTime?: number;
  /** "month", "quarter", "year", "<n>m" or "<n>y"; "" for none. */
  renewalCycle?: string;
  /** 地区代码，空字符串为自动识别；不传则不修改。 */
  region?: string;
  /** Profile fields; absent ones are left as they are. */
  group?: string;
  publicNote?: string;
  statusVisible?: boolean;
  price?: number;
  currency?: string;
  trafficQuotaGb?: number;
  trafficGuard?: boolean;
  trafficCalc?: string;
  trafficResetDay?: number;
  /** Sets this period's traffic to what the provider shows (GB). */
  trafficCorrection?: { upGb?: number; downGb?: number };
  serverIp?: string;
  serverIpV4?: string;
  serverIpV6?: string;
  serverHost?: string;
  extraIPs?: string;
  port?: string;
  tcpListenAddr?: string;
  udpListenAddr?: string;
  interfaceName?: string;
  http?: number;
  tls?: number;
  socks?: number;
}

export interface NodeSshConfigApiItem {
  host?: string;
  port?: number;
  username?: string;
  authType?: "password" | "private_key";
  password?: string;
  privateKey?: string;
  passphrase?: string;
  sudoMode?: "none" | "sudo" | "sudo_su";
  [key: string]: unknown;
}

export interface NodeSshConfigMutationPayload {
  host?: string;
  port?: number;
  username?: string;
  authType?: "password" | "private_key";
  password?: string;
  privateKey?: string;
  passphrase?: string;
  sudoMode?: "none" | "sudo" | "sudo_su";
}

export interface TunnelChainNodePayload {
  nodeId: number;
  protocol?: string;
  strategy?: string;
  connectIp?: string;
  chainType?: number;
  inx?: number;
}

export interface TunnelMutationPayload {
  id?: number;
  name?: string;
  type?: number;
  status?: number;
  forwardMode?: "agent" | "nftables";
  flow?: number;
  trafficRatio?: number;
  inIp?: string;
  ipPreference?: string;
  probeTargetHost?: string;
  probeTargetPort?: number;
  engine?: string;
  inNodeId?: TunnelChainNodePayload[];
  outNodeId?: TunnelChainNodePayload[];
  chainNodes?: TunnelChainNodePayload[][];
}

export interface ForwardMutationPayload {
  id?: number;
  name?: string;
  status?: number;
  forwardMode?: "agent" | "nftables";
  tunnelId?: number | null;
  inIp?: string;
  inPort?: number | null;
  remoteAddr?: string;
  strategy?: string;
  speedId?: number | null;
  ipMaxConn?: number;
  ipSpeedId?: number | null;
  maxConn?: number;
  proxyProtocol?: number;
  proxyProtocolReceive?: number;
  proxyProtocolSend?: number;
}

export interface UpdatePasswordPayload {
  currentPassword: string;
  newPassword: string;
  newUsername?: string;
}

export interface BackupImportPayload {
  types: string[];
  [key: string]: unknown;
}

export interface BackupImportResult {
  usersImported?: number;
  nodesImported?: number;
  tunnelsImported?: number;
  forwardsImported?: number;
  userTunnelsImported?: number;
  speedLimitsImported?: number;
  tunnelGroupsImported?: number;
  userGroupsImported?: number;
  permissionsImported?: number;
  configsImported?: number;
  inboundsImported?: number;
  autoBackup?: unknown;
}

export interface NodeMetricApiItem {
  id: number;
  nodeId: number;
  timestamp: number;
  cpuUsage: number;
  memoryUsage: number;
  diskUsage: number;
  netInBytes: number;
  netOutBytes: number;
  netInSpeed: number;
  netOutSpeed: number;
  load1: number;
  load5: number;
  load15: number;
  tcpConns: number;
  udpConns: number;
  uptime: number;
}

export interface TunnelMetricApiItem {
  id: number;
  tunnelId: number;
  nodeId: number;
  timestamp: number;
  bytesIn: number;
  bytesOut: number;
  connections: number;
  errors: number;
  avgLatencyMs: number;
}

export interface ServiceMonitorApiItem {
  id: number;
  name: string;
  // Keep as string for forward-compatibility.
  type: string;
  target: string;
  intervalSec: number;
  timeoutSec: number;
  nodeId: number;
  enabled: number;
  createdTime: number;
  updatedTime: number;
}

export interface ServiceMonitorResultApiItem {
  id: number;
  monitorId: number;
  timestamp: number;
  success: number;
  latencyMs: number;
  statusCode: number;
  errorMessage: string;
}

export interface ServiceMonitorMutationPayload {
  id?: number;
  name: string;
  type: "tcp" | "icmp";
  target: string;
  intervalSec?: number;
  timeoutSec?: number;
  nodeId?: number;
  enabled?: number;
}

export interface ServiceMonitorLimitsApiData {
  checkerScanIntervalSec: number;
  minIntervalSec: number;
  defaultIntervalSec: number;
  minTimeoutSec: number;
  defaultTimeoutSec: number;
  maxTimeoutSec: number;
}

export interface StorageSummaryApiData {
  dbType: string;
  databaseSizeBytes: number;
  databaseSizeText: string;
}

export interface SystemUpgradeCapabilityApiData {
  capable: boolean;
  reasons: string[];
  deployDir: string;
  backendContainer: string;
}

export interface SystemUpgradeVersionApiData {
  currentVersion: string;
  latestVersion: string;
  hasUpdate: boolean;
  channel: "stable" | "dev";
  reason?: string;
  capability: SystemUpgradeCapabilityApiData;
}

export interface SystemUpgradeCheckApiData extends SystemUpgradeVersionApiData {
  releases: SystemUpgradeReleaseApiItem[];
}

export interface SystemUpgradeRunApiData {
  version: string;
  channel: "stable" | "dev";
  composeAsset: string;
  helperContainer: string;
  backendImageId: string;
  message: string;
}

export interface MonitorNodeApiItem {
  id: number;
  inx: number;
  name: string;
  status: number;
  version?: string;
  updatedTime: number;
}

export interface MonitorTunnelApiItem {
  id: number;
  inx: number;
  name: string;
  status: number;
  updatedTime: number;
}

export interface TunnelQualityHopApiItem {
  fromNodeId: number;
  fromNodeName: string;
  toNodeId: number;
  toNodeName: string;
  latency: number;
  loss: number;
  targetIp?: string;
  targetPort?: number;
}

export interface TunnelQualityCandidateHopApiItem
  extends TunnelQualityHopApiItem {
  fromRole: "entry" | "middle" | "exit";
  toRole: "middle" | "exit" | "target";
  hopIndex: number;
  selected: boolean;
  errorMessage?: string;
}

export interface TunnelQualityChainDetailsApiItem {
  primaryPath?: TunnelQualityHopApiItem[];
  candidateHops?: TunnelQualityCandidateHopApiItem[];
}

export interface TunnelQualityApiItem {
  tunnelId: number;
  entryToExitLatency: number;
  exitToBingLatency: number;
  entryToExitLoss: number;
  exitToBingLoss: number;
  probeTargetHost?: string;
  probeTargetPort?: number;
  success: boolean;
  errorMessage?: string;
  timestamp: number;
  chainDetails?: string;
}

export interface InboundProbe {
  ok: boolean;
  skipped?: boolean;
  latencyMs?: number;
  /** Packet loss over the probe's samples, when made by a node agent. */
  lossPct?: number;
  /** Vantage point the probe was made from (e.g. "浙江移动"); empty means the panel server. */
  from?: string;
  error?: string;
  checkedAt: number;
  /** Per reference point results, when the node measured several. */
  points?: InboundProbePoint[];
}

export interface InboundProbePoint {
  name: string;
  /** Chosen in settings to always show on cards. */
  pinned?: boolean;
  ok: boolean;
  latencyMs?: number;
  lossPct?: number;
  error?: string;
  /** Return route to this point, e.g. "电信 CN2 GIA". */
  route?: string;
  /** The IPv6 return route of a dual-stack node, when traced. */
  routeV6?: string;
}

export interface NodeRouteHop {
  ttl: number;
  ip?: string;
  rttMs?: number;
  /** Backbone the hop belongs to: CN2, 163, 4837, 9929, CMI (CT = IPv6 ChinaNet). */
  net?: string;
}

export interface NodeRoutePoint {
  name: string;
  route?: string;
  reached: boolean;
  /** "IPv6" when traced over IPv6. */
  family?: string;
  hops?: NodeRouteHop[];
  error?: string;
  /** A dual-stack node's IPv6 trace to the same point. */
  ipv6?: NodeRoutePoint;
}

export interface LatencyTrendPoint {
  name: string;
  /** Averaged buckets; ms is null when every probe in it failed. */
  samples: { t: number; ms: number | null; lossPct: number }[];
  avgMs: number;
  maxMs: number;
  lossPct: number;
}

export interface LatencyTrend {
  since: number;
  until: number;
  points: LatencyTrendPoint[];
}

export interface NodeRoute {
  checkedAt: number;
  points: NodeRoutePoint[];
}
