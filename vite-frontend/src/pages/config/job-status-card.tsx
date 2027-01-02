import type { JobStatusApiItem } from "@/api";

import { useCallback, useEffect, useState } from "react";

import { getJobStatuses } from "@/api";
import { formatDate } from "@/components/page-kit";
import { useI18n } from "@/i18n";

const JOB_LABELS: Record<string, string> = {
  forward_cleanup: "待清理任务重试",
  traffic_guard: "流量保护",
  reach_probe: "延迟与路由探测",
  node_reconnect_probe: "重连探测",
  gist_backup: "Gist 备份",
  nftables_traffic: "nftables 流量采集",
};

const formatDuration = (ms: number): string => {
  if (!Number.isFinite(ms) || ms <= 0) {
    return "-";
  }
  if (ms < 1000) {
    return `${Math.round(ms)} ms`;
  }

  return `${(ms / 1000).toFixed(1)} s`;
};

/** 系统与升级 → 后台任务：最近运行结果、耗时与连续失败次数。 */
export function JobStatusCard() {
  const { t: tr } = useI18n();
  const [items, setItems] = useState<JobStatusApiItem[]>([]);
  const [loading, setLoading] = useState(true);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await getJobStatuses();

      if (res.code === 0 && res.data) {
        setItems(res.data.items || []);
      } else {
        setItems([]);
      }
    } catch {
      setItems([]);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  if (loading) {
    return (
      <div className="text-sm text-default-500">
        {tr("正在读取后台任务状态...")}
      </div>
    );
  }

  if (items.length === 0) {
    return (
      <div className="text-sm text-default-500">
        {tr("暂无后台任务记录，面板运行一段时间后会出现。")}
      </div>
    );
  }

  return (
    <div className="space-y-2">
      {items.map((item) => {
        const label = JOB_LABELS[item.name] ?? item.name;
        const failing = item.consecutiveFailures > 0;

        return (
          <div
            key={item.name}
            className="rounded-lg border border-divider/70 px-3 py-2 text-xs"
          >
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="font-medium text-foreground">{label}</span>
              <span className={failing ? "text-danger" : "text-success"}>
                {failing
                  ? tr("连续失败 {count} 次", {
                      count: item.consecutiveFailures,
                    })
                  : tr("正常")}
              </span>
            </div>
            <div className="mt-1 flex flex-wrap gap-x-3 gap-y-0.5 text-default-500">
              <span>
                {tr("最近运行")} {formatDate(item.lastRunTime, true) || "-"}
              </span>
              <span>
                {tr("耗时")} {formatDuration(item.lastDurationMs)}
              </span>
              <span>
                {tr("最近成功")} {formatDate(item.lastSuccessTime, true) || "-"}
              </span>
            </div>
            {failing && item.lastError && (
              <p className="mt-1 break-all text-danger">{item.lastError}</p>
            )}
          </div>
        );
      })}
    </div>
  );
}
