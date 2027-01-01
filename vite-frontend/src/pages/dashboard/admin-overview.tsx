import { useCallback, useEffect, useMemo, useState } from "react";
import { useNavigate } from "react-router-dom";
import {
  Activity,
  AlertTriangle,
  ArrowLeftRight,
  ArrowRight,
  CheckCircle2,
  Link2,
  RefreshCw,
  Server,
} from "lucide-react";

import {
  getForwardList,
  getNodeList,
  getNodeMonthTraffic,
  getNodeTrafficHistory,
  getTunnelList,
} from "@/api";
import { AnimatedPage } from "@/components/animated-page";
import { PageLoadingState } from "@/components/page-state";
import { TrafficHistoryChart } from "@/components/traffic-history-chart";
import { useVisiblePolling } from "@/hooks/use-visible-polling";
import { useI18n } from "@/i18n";
import { Button } from "@/shadcn-bridge/heroui/button";
import { formatTraffic } from "@/utils/traffic";

type ServerRow = {
  id: number;
  name: string;
  status?: number;
  serverIpV4?: string;
  serverIpV6?: string;
  serverHost?: string;
  forwardMode?: string;
  group?: string;
  trafficResetDay?: number;
};

type TunnelRow = {
  id: number;
  name: string;
  status?: number;
  type?: number;
};

type ForwardRow = {
  id: number;
  name: string;
  status?: number;
  inFlow?: number;
  outFlow?: number;
  tunnelName?: string;
  remoteAddr?: string;
};

function isOnline(status?: number) {
  return status === 1;
}

function addressOf(server: ServerRow) {
  return (
    server.serverIpV4?.trim() ||
    server.serverIpV6?.trim() ||
    server.serverHost?.trim() ||
    "等待 Agent 上报"
  );
}

function StatCard({
  icon,
  label,
  value,
  detail,
  tone = "default",
  onClick,
}: {
  icon: React.ReactNode;
  label: string;
  value: string | number;
  detail: string;
  tone?: "default" | "success" | "warning";
  onClick: () => void;
}) {
  const toneClass =
    tone === "success"
      ? "text-success"
      : tone === "warning"
        ? "text-warning"
        : "text-foreground";

  return (
    <button
      className="rounded-2xl border border-divider bg-content1 p-4 text-left transition-colors hover:border-default-400"
      type="button"
      onClick={onClick}
    >
      <div className="flex items-center justify-between gap-2 text-xs text-default-500">
        <span>{label}</span>
        <span className={toneClass}>{icon}</span>
      </div>
      <div className="mt-2 text-2xl font-semibold tabular-nums text-foreground">
        {value}
      </div>
      <div className="mt-1 truncate text-[11px] text-default-400">{detail}</div>
    </button>
  );
}

export default function DashboardPage() {
  const navigate = useNavigate();
  const { t } = useI18n();
  const [servers, setServers] = useState<ServerRow[]>([]);
  const [tunnels, setTunnels] = useState<TunnelRow[]>([]);
  const [forwards, setForwards] = useState<ForwardRow[]>([]);
  const [monthTraffic, setMonthTraffic] = useState<
    Record<string, [number, number]>
  >({});
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);

  const load = useCallback(async (silent = false) => {
    if (silent) setRefreshing(true);
    else setLoading(true);

    try {
      const [nodeRes, tunnelRes, forwardRes, monthRes] = await Promise.all([
        getNodeList().catch(() => null),
        getTunnelList().catch(() => null),
        getForwardList().catch(() => null),
        getNodeMonthTraffic().catch(() => null),
      ]);

      if (nodeRes?.code === 0 && Array.isArray(nodeRes.data)) {
        setServers(nodeRes.data as ServerRow[]);
      }
      if (tunnelRes?.code === 0 && Array.isArray(tunnelRes.data)) {
        setTunnels(tunnelRes.data as TunnelRow[]);
      }
      if (forwardRes?.code === 0 && Array.isArray(forwardRes.data)) {
        setForwards(forwardRes.data as ForwardRow[]);
      }
      if (monthRes?.code === 0 && monthRes.data) {
        setMonthTraffic(monthRes.data);
      }
    } finally {
      setLoading(false);
      setRefreshing(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  useVisiblePolling(() => load(true), 15_000, true);

  const stats = useMemo(() => {
    const onlineServers = servers.filter((server) => isOnline(server.status));
    const activeTunnels = tunnels.filter((tunnel) => tunnel.status !== 0);
    const activeForwards = forwards.filter((forward) => forward.status === 1);
    const totalIn = forwards.reduce(
      (sum, forward) => sum + (forward.inFlow || 0),
      0,
    );
    const totalOut = forwards.reduce(
      (sum, forward) => sum + (forward.outFlow || 0),
      0,
    );
    const totalTraffic = totalIn + totalOut;
    const serverMonthBytes = Object.values(monthTraffic).reduce(
      (sum, pair) => sum + (pair?.[0] ?? 0) + (pair?.[1] ?? 0),
      0,
    );
    const topForwards = [...forwards]
      .filter((forward) => (forward.inFlow || 0) + (forward.outFlow || 0) > 0)
      .sort(
        (a, b) =>
          (b.inFlow || 0) +
          (b.outFlow || 0) -
          ((a.inFlow || 0) + (a.outFlow || 0)),
      )
      .slice(0, 6);
    const topForwardMax = topForwards[0]
      ? (topForwards[0].inFlow || 0) + (topForwards[0].outFlow || 0)
      : 1;

    return {
      onlineServers: onlineServers.length,
      offlineServers: servers.length - onlineServers.length,
      activeTunnels: activeTunnels.length,
      activeForwards: activeForwards.length,
      pausedForwards: forwards.length - activeForwards.length,
      totalIn,
      totalOut,
      totalTraffic,
      serverMonthBytes,
      topForwards,
      topForwardMax,
      hasCustomResetDay: servers.some(
        (server) => Number(server.trafficResetDay ?? 0) > 1,
      ),
    };
  }, [monthTraffic, servers, tunnels, forwards]);

  const issues = useMemo(() => {
    const items: Array<{
      key: string;
      title: string;
      detail: string;
      path: string;
    }> = [];

    servers
      .filter((server) => !isOnline(server.status))
      .forEach((server) => {
        items.push({
          key: `server-${server.id}`,
          title: server.name,
          detail: t("服务器离线，Agent 尚未连接"),
          path: "/node",
        });
      });

    forwards
      .filter((forward) => forward.status !== 1)
      .forEach((forward) => {
        items.push({
          key: `forward-${forward.id}`,
          title: forward.name,
          detail: t("转发规则已暂停或等待下发"),
          path: "/forward",
        });
      });

    return items.slice(0, 6);
  }, [servers, forwards, t]);

  if (loading) {
    return <PageLoadingState message={t("正在加载...")} />;
  }

  return (
    <AnimatedPage className="px-4 py-6 lg:px-10 lg:py-8">
      <div className="mb-6 flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold text-foreground">{t("概览")}</h1>
          <p className="mt-1 text-sm text-default-500">
            {t("纯转发面板：管理服务器、隧道和端口转发规则")}
          </p>
        </div>
        <Button
          isDisabled={refreshing}
          size="sm"
          startContent={
            <RefreshCw className={refreshing ? "animate-spin" : ""} />
          }
          variant="flat"
          onPress={() => void load(true)}
        >
          {t("刷新")}
        </Button>
      </div>

      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <StatCard
          detail={t("{offline} 台离线", { offline: stats.offlineServers })}
          icon={<Server className="h-4 w-4" />}
          label={t("在线服务器")}
          tone={stats.offlineServers > 0 ? "warning" : "success"}
          value={`${stats.onlineServers}/${servers.length}`}
          onClick={() => navigate("/node")}
        />
        <StatCard
          detail={t("用于跨服务器转发")}
          icon={<Link2 className="h-4 w-4" />}
          label={t("可用隧道")}
          value={`${stats.activeTunnels}/${tunnels.length}`}
          onClick={() => navigate("/tunnel")}
        />
        <StatCard
          detail={t("{paused} 条暂停", { paused: stats.pausedForwards })}
          icon={<ArrowLeftRight className="h-4 w-4" />}
          label={t("运行中的转发")}
          tone={stats.pausedForwards > 0 ? "warning" : "success"}
          value={`${stats.activeForwards}/${forwards.length}`}
          onClick={() => navigate("/forward")}
        />
        <StatCard
          detail={t("全部规则累计流量")}
          icon={<Activity className="h-4 w-4" />}
          label={t("累计流量")}
          value={formatTraffic(stats.totalTraffic)}
          onClick={() => navigate("/forward")}
        />
      </div>

      <section className="mt-6 rounded-2xl border border-divider bg-content1 p-4">
        <div className="mb-4 flex items-center justify-between gap-2">
          <h2 className="text-sm font-semibold text-foreground">
            {t("流量统计")}
          </h2>
          <button
            className="inline-flex items-center gap-1 text-xs text-default-500 hover:text-foreground"
            type="button"
            onClick={() => navigate("/forward")}
          >
            {t("查看转发规则")}
            <ArrowRight className="h-3.5 w-3.5" />
          </button>
        </div>

        <div className="grid grid-cols-1 gap-5 lg:grid-cols-[minmax(300px,0.8fr)_minmax(0,1.2fr)]">
          <div className="min-w-0 space-y-4">
            <div className="grid grid-cols-2 gap-2.5">
              <div
                className="rounded-xl bg-default-50 px-3 py-3 dark:bg-default-100/30"
                title={t(
                  "各服务器按各自计费重置日（面板时区）统计的当前周期总流量",
                )}
              >
                <div className="text-[11px] text-default-400">
                  {stats.hasCustomResetDay
                    ? t("服务器本周期总流量")
                    : t("服务器本月总流量")}
                </div>
                <div className="mt-1 text-lg font-semibold tabular-nums text-foreground">
                  {formatTraffic(stats.serverMonthBytes)}
                </div>
              </div>
              <div className="rounded-xl bg-default-50 px-3 py-3 dark:bg-default-100/30">
                <div className="text-[11px] text-default-400">
                  {t("转发累计流量")}
                </div>
                <div className="mt-1 text-lg font-semibold tabular-nums text-foreground">
                  {formatTraffic(stats.totalTraffic)}
                </div>
                <div className="truncate text-[11px] tabular-nums text-default-400">
                  ↑ {formatTraffic(stats.totalIn)} · ↓{" "}
                  {formatTraffic(stats.totalOut)}
                </div>
              </div>
            </div>

            <div>
              <div className="mb-2.5 text-xs font-medium text-default-500">
                {t("转发规则流量排行")}
              </div>
              {stats.topForwards.length === 0 ? (
                <p className="rounded-xl bg-default-50 px-3 py-6 text-center text-xs text-default-400 dark:bg-default-100/30">
                  {t("还没有流量数据")}
                </p>
              ) : (
                <div className="space-y-3">
                  {stats.topForwards.map((forward) => {
                    const total =
                      (forward.inFlow || 0) + (forward.outFlow || 0);

                    return (
                      <button
                        key={forward.id}
                        className="block w-full text-left transition-opacity hover:opacity-80"
                        type="button"
                        onClick={() => navigate("/forward")}
                      >
                        <div className="flex items-center justify-between gap-2 text-xs">
                          <span className="min-w-0 truncate font-medium text-foreground">
                            {forward.name}
                            <span className="ml-1.5 font-normal text-default-400">
                              {forward.tunnelName || t("未分类")}
                            </span>
                          </span>
                          <span className="shrink-0 tabular-nums text-default-500">
                            {formatTraffic(total)}
                          </span>
                        </div>
                        <div className="mt-1.5 h-1.5 overflow-hidden rounded-full bg-default-100">
                          <div
                            className="h-full rounded-full bg-foreground/80"
                            style={{
                              width: `${Math.max(4, (total / stats.topForwardMax) * 100)}%`,
                            }}
                          />
                        </div>
                      </button>
                    );
                  })}
                </div>
              )}
            </div>
          </div>

          <div className="min-w-0 rounded-xl border border-divider/70 bg-default-50/40 p-3 dark:bg-default-100/15">
            <TrafficHistoryChart
              compact
              cacheKey="all-nodes"
              fetchData={(range) => getNodeTrafficHistory(0, range)}
            />
          </div>
        </div>
      </section>

      <div className="mt-6 grid grid-cols-1 gap-4 lg:grid-cols-[1.15fr_0.85fr]">
        <section className="rounded-2xl border border-divider bg-content1 p-4">
          <div className="mb-3 flex items-center justify-between gap-2">
            <h2 className="text-sm font-semibold text-foreground">
              {t("服务器")}
            </h2>
            <button
              className="inline-flex items-center gap-1 text-xs text-default-500 hover:text-foreground"
              type="button"
              onClick={() => navigate("/node")}
            >
              {t("管理服务器")}
              <ArrowRight className="h-3.5 w-3.5" />
            </button>
          </div>
          {servers.length === 0 ? (
            <p className="py-8 text-center text-sm text-default-400">
              {t("还没有服务器，先添加一台并安装 Agent")}
            </p>
          ) : (
            <div className="divide-y divide-divider/70">
              {servers.slice(0, 6).map((server) => (
                <button
                  key={server.id}
                  className="flex w-full items-center gap-3 py-2.5 text-left"
                  type="button"
                  onClick={() => navigate("/node")}
                >
                  <span
                    className={`h-2 w-2 shrink-0 rounded-full ${
                      isOnline(server.status) ? "bg-success" : "bg-default-300"
                    }`}
                  />
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-sm font-medium text-foreground">
                      {server.name}
                    </span>
                    <span className="block truncate text-xs text-default-400">
                      {addressOf(server)}
                    </span>
                  </span>
                  <span className="shrink-0 text-xs text-default-400">
                    {server.forwardMode === "nftables" ? "nftables" : "Agent"}
                  </span>
                </button>
              ))}
            </div>
          )}
        </section>

        <section className="rounded-2xl border border-divider bg-content1 p-4">
          <div className="mb-3 flex items-center justify-between gap-2">
            <h2 className="text-sm font-semibold text-foreground">
              {t("需要处理")}
            </h2>
            <span className="text-xs tabular-nums text-default-400">
              {issues.length}
            </span>
          </div>
          {issues.length === 0 ? (
            <div className="flex items-center gap-2 rounded-xl bg-success-50 px-3 py-3 text-sm text-success-700 dark:bg-success-100/10 dark:text-success">
              <CheckCircle2 className="h-4 w-4 shrink-0" />
              {t("服务器和转发规则状态正常")}
            </div>
          ) : (
            <div className="space-y-2">
              {issues.map((issue) => (
                <button
                  key={issue.key}
                  className="flex w-full items-start gap-2 rounded-xl bg-warning-50/70 px-3 py-2.5 text-left dark:bg-warning-100/10"
                  type="button"
                  onClick={() => navigate(issue.path)}
                >
                  <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0 text-warning" />
                  <span className="min-w-0">
                    <span className="block truncate text-sm font-medium text-foreground">
                      {issue.title}
                    </span>
                    <span className="block text-xs text-default-500">
                      {issue.detail}
                    </span>
                  </span>
                </button>
              ))}
            </div>
          )}
        </section>
      </div>

      <section className="mt-4 rounded-2xl border border-divider bg-content1 p-4">
        <div className="mb-3 flex items-center justify-between gap-2">
          <h2 className="text-sm font-semibold text-foreground">
            {t("最近转发规则")}
          </h2>
          <button
            className="inline-flex items-center gap-1 text-xs text-default-500 hover:text-foreground"
            type="button"
            onClick={() => navigate("/forward")}
          >
            {t("查看全部")}
            <ArrowRight className="h-3.5 w-3.5" />
          </button>
        </div>
        {forwards.length === 0 ? (
          <p className="py-8 text-center text-sm text-default-400">
            {t("还没有转发规则")}
          </p>
        ) : (
          <div className="divide-y divide-divider/70">
            {forwards.slice(0, 8).map((forward) => (
              <button
                key={forward.id}
                className="flex w-full items-center gap-3 py-2.5 text-left"
                type="button"
                onClick={() => navigate("/forward")}
              >
                <span
                  className={`h-2 w-2 shrink-0 rounded-full ${
                    forward.status === 1 ? "bg-success" : "bg-warning"
                  }`}
                />
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-sm font-medium text-foreground">
                    {forward.name}
                  </span>
                  <span className="block truncate text-xs text-default-400">
                    {forward.tunnelName || t("未分类")} ·{" "}
                    {forward.remoteAddr || "-"}
                  </span>
                </span>
                <span className="shrink-0 text-xs tabular-nums text-default-500">
                  {formatTraffic(
                    (forward.inFlow || 0) + (forward.outFlow || 0),
                  )}
                </span>
              </button>
            ))}
          </div>
        )}
      </section>
    </AnimatedPage>
  );
}
