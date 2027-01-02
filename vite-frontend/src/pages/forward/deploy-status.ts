import type { ForwardDeployStatus } from "./types";

import { formatDate } from "@/components/page-kit";

/** Human readable line for one entry server's last deploy outcome. */
export const formatForwardDeployStatus = (
  status: ForwardDeployStatus,
): string => {
  const node = status.nodeName || `#${status.nodeId}`;

  switch (status.state) {
    case "ok": {
      const when = status.lastSuccessTime
        ? `（${formatDate(status.lastSuccessTime, true)}）`
        : "";

      return `${node} · 已同步${when}`;
    }
    case "failed":
      return `${node} · 同步失败：${status.lastError || "未知错误"}`;
    case "pending": {
      const reason = status.pendingReason || "等待重试";
      const retry =
        status.retryCount > 0 ? `（已重试 ${status.retryCount} 次）` : "";

      return `${node} · 待同步：${reason}${retry}`;
    }
    default:
      return `${node} · ${status.state || "未知状态"}`;
  }
};

export const buildForwardDeployStatusLines = (
  statuses?: ForwardDeployStatus[],
): string[] => (statuses || []).map(formatForwardDeployStatus);

export const hasForwardDeployIssue = (
  statuses?: ForwardDeployStatus[],
): boolean =>
  (statuses || []).some(
    (status) => status.state === "failed" || status.state === "pending",
  );

/** Compact hint used for the list warning tooltip. */
export const forwardDeployIssueHint = (
  statuses?: ForwardDeployStatus[],
): string =>
  buildForwardDeployStatusLines(
    (statuses || []).filter(
      (status) => status.state === "failed" || status.state === "pending",
    ),
  ).join("\n");
