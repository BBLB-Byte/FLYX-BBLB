import type {
  TunnelQualityApiItem,
  TunnelQualityCandidateHopApiItem,
  TunnelQualityChainDetailsApiItem,
  TunnelQualityHopApiItem,
} from "@/api/types";

import React, { useMemo } from "react";
import {
  LineChart,
  Line,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  ResponsiveContainer,
} from "recharts";
import { RefreshCw, Activity, ArrowRight } from "lucide-react";

import { useI18n } from "@/i18n";
import {
  formatTraffic,
  formatTrafficAxis,
  formatTrafficCompact,
} from "@/utils/traffic";
import { Button } from "@/shadcn-bridge/heroui/button";
import { Card, CardBody, CardHeader } from "@/shadcn-bridge/heroui/card";
import { Chip } from "@/shadcn-bridge/heroui/chip";
import { Select, SelectItem } from "@/shadcn-bridge/heroui/select";
export const DEFAULT_PROBE_TARGET_LABEL = "www.bing.com:443";

export const probeTargetLabel = (quality?: TunnelQualityApiItem | null) => {
  if (!quality?.probeTargetHost || !quality.probeTargetPort) {
    return DEFAULT_PROBE_TARGET_LABEL;
  }

  const host = quality.probeTargetHost.includes(":")
    ? `[${quality.probeTargetHost}]`
    : quality.probeTargetHost;

  return `${host}:${quality.probeTargetPort}`;
};

export const formatTimestamp = (ts: number, rangeMs?: number): string => {
  const date = new Date(ts);
  const includeDate = (rangeMs ?? 0) >= 24 * 60 * 60 * 1000;

  if (includeDate) {
    return date.toLocaleString("zh-CN", {
      month: "2-digit",
      day: "2-digit",
      hour: "2-digit",
      minute: "2-digit",
    });
  }

  return date.toLocaleTimeString("zh-CN", {
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  });
};

export function LatencyDisplay({
  value,
  loading,
}: {
  value?: number;
  loading?: boolean;
}) {
  if (loading) {
    return <RefreshCw className="w-3 h-3 animate-spin inline text-primary" />;
  }
  if (value === undefined || value < 0) {
    return <span className="text-default-400">-</span>;
  }
  const ms = value.toFixed(0);
  let colorClass = "text-success";

  if (value > 200) colorClass = "text-danger";
  else if (value > 100) colorClass = "text-warning";
  else if (value > 50) colorClass = "text-primary";

  return (
    <span className={`font-mono text-xs font-semibold ${colorClass}`}>
      {ms}ms
    </span>
  );
}

export function LiveDot() {
  return (
    <span className="relative flex h-2 w-2">
      <span className="animate-ping absolute inline-flex h-full w-full rounded-full bg-success opacity-75" />
      <span className="relative inline-flex rounded-full h-2 w-2 bg-success" />
    </span>
  );
}

export const UPTIME_KUMA_BARS_COUNT = 30;

export function UptimeHistoryBar({
  history = [],
  type,
  latestValue,
}: {
  history?: TunnelQualityApiItem[];
  type: "entryToExit" | "exitToBing";
  latestValue?: number;
}) {
  const bars = [...Array(UPTIME_KUMA_BARS_COUNT)].map((_, i) => {
    const historyIndex = history.length - UPTIME_KUMA_BARS_COUNT + i;

    if (historyIndex >= 0 && historyIndex < history.length) {
      return history[historyIndex];
    }

    return null;
  });

  return (
    <div className="flex flex-col gap-1.5">
      <div className="flex items-center gap-[3px]">
        {bars.map((q, idx) => {
          if (!q) {
            return (
              <div
                key={idx}
                className="w-1.5 h-4 rounded-full bg-default-200 dark:bg-default-100/50"
                title="暂无数据"
              />
            );
          }
          const isEntry = type === "entryToExit";
          const latency = isEntry ? q.entryToExitLatency : q.exitToBingLatency;
          const loss = isEntry ? q.entryToExitLoss : q.exitToBingLoss;
          const timeStr = new Date(q.timestamp).toLocaleTimeString("zh-CN");

          let colorClass = "bg-success";
          let statusText = "优秀";

          if (q.errorMessage || (loss !== undefined && loss > 0)) {
            colorClass = "bg-danger";
            statusText = q.errorMessage ? "错误" : `丢包 ${loss?.toFixed(1)}%`;
          } else if (latency < 0) {
            colorClass = "bg-danger";
            statusText = "探测失败";
          } else if (latency > 200) {
            colorClass = "bg-danger";
            statusText = "极差";
          } else if (latency > 100) {
            colorClass = "bg-warning";
            statusText = "较差";
          }

          const displayLatency = latency >= 0 ? `${latency.toFixed(0)}ms` : "-";
          const tooltip = `${timeStr} | ${displayLatency} | ${statusText} | 测试目标: ${probeTargetLabel(q)}`;

          return (
            <div
              key={q.timestamp || idx}
              className={`w-1.5 h-4 rounded-full transition-colors cursor-help hover:opacity-80 ${colorClass}`}
              title={tooltip}
            />
          );
        })}
      </div>
      {latestValue !== undefined && (
        <div>
          <LatencyDisplay value={latestValue} />
        </div>
      )}
    </div>
  );
}

export const TIME_RANGE_OPTIONS = [
  { key: String(15 * 60 * 1000), label: "15分钟" },
  { key: String(60 * 60 * 1000), label: "1小时" },
  { key: String(6 * 60 * 60 * 1000), label: "6小时" },
  { key: String(24 * 60 * 60 * 1000), label: "24小时" },
];

export function TimeRangeSelect({
  value,
  onChange,
}: {
  value: number;
  onChange: (v: number) => void;
}) {
  return (
    <Select
      className="w-28"
      selectedKeys={[String(value)]}
      onSelectionChange={(keys) => {
        const v = Number(Array.from(keys)[0]);

        if (v > 0) onChange(v);
      }}
    >
      {TIME_RANGE_OPTIONS.map((opt) => (
        <SelectItem key={opt.key}>{opt.label}</SelectItem>
      ))}
    </Select>
  );
}

export interface QualityChartCardProps {
  rangeMs: number;
  onRangeChange: (v: number) => void;
  loading: boolean;
  error: string | null;
  data: Array<{
    time: string;
    entryToExit: number | null;
    exitToBing: number | null;
  }>;
  tunnelId: number;
  onRefresh: (id: number) => void;
}

export const QualityChartCard = React.memo(function QualityChartCard({
  rangeMs,
  onRangeChange,
  loading,
  error,
  data,
  tunnelId,
  onRefresh,
}: QualityChartCardProps) {
  return (
    <Card>
      <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-2">
        <h3 className="text-base font-semibold">质量趋势</h3>
        <div className="flex items-center gap-2">
          <TimeRangeSelect value={rangeMs} onChange={onRangeChange} />
          <Button
            isLoading={loading}
            size="sm"
            variant="flat"
            onPress={() => onRefresh(tunnelId)}
          >
            <RefreshCw className="w-4 h-4 mr-1" />
            刷新
          </Button>
        </div>
      </CardHeader>
      <CardBody>
        {loading ? (
          <div className="flex justify-center py-8">
            <RefreshCw className="w-6 h-6 animate-spin" />
          </div>
        ) : error ? (
          <div className="text-center py-8 text-danger text-sm">{error}</div>
        ) : data.length > 0 ? (
          <div className="h-64">
            <ResponsiveContainer height="100%" width="100%">
              <LineChart data={data}>
                <CartesianGrid opacity={0.3} strokeDasharray="3 3" />
                <XAxis dataKey="time" fontSize={11} tick={{ fill: "#888" }} />
                <YAxis
                  fontSize={11}
                  label={{
                    value: "延迟 (ms)",
                    angle: -90,
                    position: "insideLeft",
                    style: { fontSize: 11, fill: "#888" },
                  }}
                  tick={{ fill: "#888" }}
                  tickFormatter={(v: any) => `${Number(v).toFixed(0)}ms`}
                />
                <Tooltip
                  contentStyle={{
                    backgroundColor: "rgba(0,0,0,0.85)",
                    border: "none",
                    borderRadius: "8px",
                    fontSize: 12,
                  }}
                  formatter={(value: unknown, name: string) => {
                    const n = Number(value);

                    if (!Number.isFinite(n)) return "-";
                    const label =
                      name === "entryToExit"
                        ? "入口→出口"
                        : name === "exitToBing"
                          ? "出口→测试目标"
                          : name;

                    return [`${n.toFixed(1)}ms`, label];
                  }}
                  labelStyle={{ color: "#fff" }}
                />
                <Line
                  connectNulls
                  dataKey="entryToExit"
                  dot={false}
                  name="entryToExit"
                  stroke="#10b981"
                  strokeWidth={2}
                  type="monotone"
                />
                <Line
                  connectNulls
                  dataKey="exitToBing"
                  dot={false}
                  name="exitToBing"
                  stroke="#3b82f6"
                  strokeWidth={2}
                  type="monotone"
                />
              </LineChart>
            </ResponsiveContainer>
          </div>
        ) : (
          <div className="text-center py-8 text-default-500">
            暂无质量历史数据
          </div>
        )}
      </CardBody>
    </Card>
  );
});

export interface TrafficChartCardProps {
  rangeMs: number;
  onRangeChange: (v: number) => void;
  loading: boolean;
  error: string | null;
  data: Array<{
    time: string;
    bytesIn: number;
    bytesOut: number;
    connections: number;
  }>;
  tunnelId: number;
  onRefresh: (id: number) => void;
}

export const TrafficChartCard = React.memo(function TrafficChartCard({
  rangeMs,
  onRangeChange,
  loading,
  error,
  data,
  tunnelId,
  onRefresh,
}: TrafficChartCardProps) {
  const { t } = useI18n();
  const yFormatter = (value: unknown) => formatTrafficAxis(Number(value));
  const tooltipFormatter = (value: unknown) => formatTraffic(Number(value));
  const totals = useMemo(() => {
    let down = 0;
    let up = 0;

    for (const row of data) {
      down += Number(row.bytesIn) || 0;
      up += Number(row.bytesOut) || 0;
    }

    return { down, up, total: down + up };
  }, [data]);

  return (
    <Card>
      <CardHeader className="flex flex-row flex-wrap items-center justify-between gap-2">
        <h3 className="text-base font-semibold">{t("流量趋势")}</h3>
        <div className="flex items-center gap-2">
          <TimeRangeSelect value={rangeMs} onChange={onRangeChange} />
          <Button
            isLoading={loading}
            size="sm"
            variant="flat"
            onPress={() => onRefresh(tunnelId)}
          >
            <RefreshCw className="w-4 h-4 mr-1" />
            {t("刷新")}
          </Button>
        </div>
      </CardHeader>
      <CardBody className="space-y-3">
        {data.length > 0 && (
          <div className="grid grid-cols-3 gap-2">
            <div className="rounded-xl bg-default-100/80 px-3 py-2 dark:bg-default-100/40">
              <div className="flex items-center gap-1.5 text-xs text-default-500">
                <span className="h-2 w-2 rounded-full bg-blue-600" />
                {t("下载流量")}
              </div>
              <div className="mt-0.5 font-mono text-sm font-semibold tabular-nums text-blue-700 dark:text-blue-400">
                {formatTrafficCompact(totals.down)}
              </div>
            </div>
            <div className="rounded-xl bg-default-100/80 px-3 py-2 dark:bg-default-100/40">
              <div className="flex items-center gap-1.5 text-xs text-default-500">
                <span className="h-2 w-2 rounded-full bg-orange-600" />
                {t("上传流量")}
              </div>
              <div className="mt-0.5 font-mono text-sm font-semibold tabular-nums text-orange-700 dark:text-orange-400">
                {formatTrafficCompact(totals.up)}
              </div>
            </div>
            <div className="rounded-xl bg-default-100/80 px-3 py-2 dark:bg-default-100/40">
              <div className="text-xs text-default-500">{t("合计")}</div>
              <div className="mt-0.5 font-mono text-sm font-semibold tabular-nums text-foreground">
                {formatTrafficCompact(totals.total)}
              </div>
            </div>
          </div>
        )}
        {loading ? (
          <div className="flex justify-center py-8">
            <RefreshCw className="w-6 h-6 animate-spin" />
          </div>
        ) : error ? (
          <div className="text-center py-8 text-danger text-sm">{error}</div>
        ) : data.length > 0 ? (
          <div className="h-64">
            <ResponsiveContainer height="100%" width="100%">
              <LineChart
                data={data}
                margin={{ top: 8, right: 8, left: 0, bottom: 0 }}
              >
                <CartesianGrid
                  stroke="currentColor"
                  strokeDasharray="3 3"
                  strokeOpacity={0.12}
                  vertical={false}
                />
                <XAxis
                  axisLine={false}
                  dataKey="time"
                  minTickGap={24}
                  tick={{ fill: "currentColor", opacity: 0.55, fontSize: 11 }}
                  tickLine={false}
                />
                <YAxis
                  axisLine={false}
                  tick={{ fill: "currentColor", opacity: 0.55, fontSize: 11 }}
                  tickFormatter={yFormatter}
                  tickLine={false}
                  width={48}
                />
                <Tooltip
                  contentStyle={{
                    backgroundColor: "var(--content1)",
                    border: "1px solid var(--divider)",
                    borderRadius: "12px",
                    color: "var(--foreground)",
                    fontSize: 12,
                    boxShadow: "0 10px 25px -5px rgba(0, 0, 0, 0.25)",
                  }}
                  formatter={tooltipFormatter}
                  labelStyle={{
                    color: "var(--foreground)",
                    fontWeight: 500,
                    marginBottom: 4,
                  }}
                />
                <Line
                  dataKey="bytesIn"
                  dot={false}
                  isAnimationActive={false}
                  name={t("下载流量")}
                  stroke="#2563eb"
                  strokeWidth={2}
                  type="monotone"
                />
                <Line
                  dataKey="bytesOut"
                  dot={false}
                  isAnimationActive={false}
                  name={t("上传流量")}
                  stroke="#ea580c"
                  strokeWidth={2}
                  type="monotone"
                />
              </LineChart>
            </ResponsiveContainer>
          </div>
        ) : (
          <div className="text-center py-8 text-default-500">
            {t("暂无流量数据")}
          </div>
        )}
      </CardBody>
    </Card>
  );
});

export const parseTunnelQualityChainDetails = (
  raw?: string,
): TunnelQualityChainDetailsApiItem => {
  if (!raw) return {};
  try {
    const parsed: unknown = JSON.parse(raw);

    // Backward-compatible with historical rows that stored the primary path
    // directly as a JSON array.
    if (Array.isArray(parsed)) {
      return { primaryPath: parsed as TunnelQualityHopApiItem[] };
    }
    if (parsed && typeof parsed === "object") {
      return parsed as TunnelQualityChainDetailsApiItem;
    }
  } catch {
    return {};
  }

  return {};
};

export type TunnelTopologyHop = TunnelQualityHopApiItem & {
  errorMessage?: string;
};

export interface TunnelTopologyPath {
  key: string;
  hops: TunnelTopologyHop[];
  alternativeNodeIndex?: number;
}

export const tunnelTopologyHopKey = (fromNodeId: number, toNodeId: number) =>
  `${fromNodeId}:${toNodeId}`;

export const buildTunnelTopologyPaths = (
  details: TunnelQualityChainDetailsApiItem,
): TunnelTopologyPath[] => {
  const primaryHops = details.primaryPath ?? [];
  const candidates = details.candidateHops ?? [];

  if (primaryHops.length === 0) {
    const publicCandidates = candidates.filter(
      (candidate) => candidate.toRole === "target",
    );
    const selected = publicCandidates.find((candidate) => candidate.selected);
    const paths: TunnelTopologyPath[] = [];

    if (selected) {
      paths.push({ key: "primary-public", hops: [selected] });
    }
    for (const candidate of publicCandidates) {
      if (candidate.selected) continue;
      paths.push({
        key: `alternative-public-${candidate.fromNodeId}`,
        hops: [candidate],
        alternativeNodeIndex: 0,
      });
    }

    return paths;
  }

  const primaryNodeIds = [
    primaryHops[0].fromNodeId,
    ...primaryHops.map((hop) => hop.toNodeId),
  ];
  const internalCandidates = candidates.filter(
    (candidate) => candidate.toRole !== "target",
  );
  const candidateHopMap = new Map<string, TunnelQualityCandidateHopApiItem>();
  const alternativeNodes = new Map<
    string,
    { column: number; nodeId: number }
  >();

  for (const candidate of internalCandidates) {
    candidateHopMap.set(
      tunnelTopologyHopKey(candidate.fromNodeId, candidate.toNodeId),
      candidate,
    );

    const sourceColumn = candidate.hopIndex;
    const targetColumn = candidate.hopIndex + 1;

    if (
      sourceColumn >= 0 &&
      sourceColumn < primaryNodeIds.length &&
      candidate.fromNodeId !== primaryNodeIds[sourceColumn]
    ) {
      alternativeNodes.set(`${sourceColumn}:${candidate.fromNodeId}`, {
        column: sourceColumn,
        nodeId: candidate.fromNodeId,
      });
    }
    if (
      targetColumn >= 0 &&
      targetColumn < primaryNodeIds.length &&
      candidate.toNodeId !== primaryNodeIds[targetColumn]
    ) {
      alternativeNodes.set(`${targetColumn}:${candidate.toNodeId}`, {
        column: targetColumn,
        nodeId: candidate.toNodeId,
      });
    }
  }

  const paths: TunnelTopologyPath[] = [{ key: "primary", hops: primaryHops }];

  for (const alternative of alternativeNodes.values()) {
    const nodeIds = [...primaryNodeIds];

    nodeIds[alternative.column] = alternative.nodeId;
    const hops: TunnelTopologyHop[] = [];

    for (let index = 0; index < nodeIds.length - 1; index += 1) {
      const fromNodeId = nodeIds[index];
      const toNodeId = nodeIds[index + 1];
      const usesPrimaryEdge =
        fromNodeId === primaryNodeIds[index] &&
        toNodeId === primaryNodeIds[index + 1];
      const hop = usesPrimaryEdge
        ? primaryHops[index]
        : candidateHopMap.get(tunnelTopologyHopKey(fromNodeId, toNodeId));

      if (!hop) break;
      hops.push(hop);
    }

    if (hops.length === primaryHops.length) {
      paths.push({
        key: `alternative-${alternative.column}-${alternative.nodeId}`,
        hops,
        alternativeNodeIndex: alternative.column,
      });
    }
  }

  return paths;
};

export function TunnelTopologyPathRow({ path }: { path: TunnelTopologyPath }) {
  return (
    <div className="flex min-w-max items-center py-2">
      {path.hops.map((hop, index) => {
        const hasError =
          Boolean(hop.errorMessage) || hop.latency < 0 || hop.loss > 0;
        const colorClass =
          hop.latency < 0 || hop.errorMessage
            ? "text-danger"
            : hop.loss > 0
              ? "text-warning"
              : "text-success";
        const borderColor = hasError ? "border-danger" : "";

        return (
          <React.Fragment
            key={`${path.key}-${hop.fromNodeId}-${hop.toNodeId}-${index}`}
          >
            {index === 0 ? (
              <TopologyNodeChip
                isAlternative={path.alternativeNodeIndex === 0}
                name={hop.fromNodeName}
              />
            ) : null}
            <div
              className="relative mx-1 flex min-w-[70px] shrink-0 flex-col items-center justify-center"
              title={hop.errorMessage}
            >
              <span
                className={`mb-1 text-[10px] font-mono leading-none ${colorClass}`}
              >
                {hop.latency >= 0 && !hop.errorMessage
                  ? `${hop.latency.toFixed(0)}ms`
                  : "超时"}
              </span>
              <div
                className={`relative flex h-[2px] w-full items-center justify-end bg-default-200 ${hop.latency < 0 || hop.errorMessage ? "!bg-danger" : ""}`}
              >
                <ArrowRight
                  className={`absolute -right-2 z-10 h-3.5 w-3.5 rounded-full bg-background p-[1px] ${colorClass}`}
                />
              </div>
              <span
                className={`mt-1.5 text-[10px] font-mono leading-none ${hop.errorMessage || hop.loss > 0 ? "text-warning" : "text-default-400"}`}
              >
                {hop.errorMessage ? "探测失败" : `${hop.loss.toFixed(0)}% 丢包`}
              </span>
            </div>
            <TopologyNodeChip
              borderColor={borderColor}
              isAlternative={path.alternativeNodeIndex === index + 1}
              name={hop.toNodeName}
            />
          </React.Fragment>
        );
      })}
    </div>
  );
}

export function TopologyNodeChip({
  name,
  isAlternative = false,
  borderColor = "",
}: {
  name: string;
  isAlternative?: boolean;
  borderColor?: string;
}) {
  return (
    <Chip
      className={`shrink-0 font-mono ${borderColor}`}
      size="sm"
      variant="flat"
    >
      <span className="flex items-center gap-1.5">
        <span>{name}</span>
        {isAlternative ? (
          <span className="rounded-full bg-warning/20 px-1.5 py-0.5 text-[9px] font-semibold leading-none text-warning">
            备选
          </span>
        ) : null}
      </span>
    </Chip>
  );
}

export const ForwardingChainTopology = React.memo(
  function ForwardingChainTopology({ hopsStr }: { hopsStr?: string }) {
    const details = useMemo(
      () => parseTunnelQualityChainDetails(hopsStr),
      [hopsStr],
    );
    const topologyPaths = useMemo(
      () => buildTunnelTopologyPaths(details),
      [details],
    );

    if (topologyPaths.length === 0) return null;

    return (
      <Card className="mt-4">
        <CardHeader className="py-3 px-4 flex flex-row items-center justify-between pb-1">
          <h3 className="text-sm font-semibold flex items-center gap-1.5 text-default-700">
            <Activity className="w-4 h-4 text-primary" />
            全链路拓扑状态 (实时)
          </h3>
        </CardHeader>
        <CardBody className="py-2 px-4 pb-4">
          <div className="max-h-80 space-y-1 overflow-auto pb-1">
            {topologyPaths.map((path, index) => (
              <div
                key={path.key}
                className={
                  index === 0
                    ? "overflow-x-auto"
                    : "overflow-x-auto border-t border-dashed border-divider/60"
                }
              >
                <TunnelTopologyPathRow path={path} />
              </div>
            ))}
          </div>
        </CardBody>
      </Card>
    );
  },
);
