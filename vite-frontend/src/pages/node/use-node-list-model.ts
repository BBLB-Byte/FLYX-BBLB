import type { Node, NodeFilterMode, NodeTab } from "@/pages/node/types";

import { useCallback, useMemo } from "react";

import { groupItems } from "@/components/group";
import {
  getNodeExpiryMeta,
  getNodeReminderEnabled,
} from "@/pages/node/helpers";
import {
  getNodeMonthBytes,
  getNodePrimaryLatencyMs,
  nodeNeedsAttention,
  type NodeBizCount,
  type NodeGroupMode,
  type NodeSortMode,
  type NodeStatusFilter,
  type NodeViewMode,
} from "@/pages/node/node-views";
import { nodeRegionLabel } from "@/pages/node/region";

// The 分组 filter value for servers without a group.
export const NO_GROUP = "\u0000";

export interface NodeListModelOptions {
  nodeList: Node[];
  nodeOrder: number[];
  activeTab: NodeTab;
  localSearchKeyword: string;
  remoteSearchKeyword: string;
  nodeFilterMode: NodeFilterMode;
  groupFilter: string;
  statusFilter: NodeStatusFilter;
  sortMode: NodeSortMode;
  groupMode: NodeGroupMode;
  viewMode: NodeViewMode;
  monthTraffic: Record<string, [number, number]>;
  bizCounts: Map<number, NodeBizCount>;
  tr: (zh: string) => string;
  isGroupCollapsed: (id: string) => boolean;
  setLocalSearchKeyword: (value: string) => void;
  setRemoteSearchKeyword: (value: string) => void;
}

/**
 * Derived view model for the server list: expiry counters, keyword / status /
 * group filtering, sorting, grouping and the summary strip.
 */
export function useNodeListModel(options: NodeListModelOptions) {
  const {
    nodeList,
    nodeOrder,
    activeTab,
    localSearchKeyword,
    remoteSearchKeyword,
    nodeFilterMode,
    groupFilter,
    statusFilter,
    sortMode,
    groupMode,
    viewMode,
    monthTraffic,
    bizCounts,
    tr,
    isGroupCollapsed,
    setLocalSearchKeyword,
    setRemoteSearchKeyword,
  } = options;
  const nodeExpiryStats = useMemo(() => {
    return nodeList.reduce(
      (acc, node) => {
        if (node.isRemote === 1) {
          return acc;
        }

        const meta = getNodeExpiryMeta(node.expiryTime, node.renewalCycle);

        if (meta.state === "expired") acc.expired += 1;
        if (meta.state === "expiringSoon") acc.expiringSoon += 1;
        if (getNodeReminderEnabled(node)) {
          acc.withExpiry += 1;
        }

        return acc;
      },
      { expired: 0, expiringSoon: 0, withExpiry: 0 },
    );
  }, [nodeList]);

  // 根据排序顺序获取服务器列表
  const sortedNodes = useMemo((): Node[] => {
    if (!nodeList || nodeList.length === 0) return [];

    const sortedByDb = [...nodeList].sort((a, b) => {
      const aInx = a.inx ?? 0;
      const bInx = b.inx ?? 0;

      return aInx - bInx;
    });

    // 如果数据库中没有排序信息，则使用本地存储的顺序
    if (
      nodeOrder &&
      nodeOrder.length > 0 &&
      sortedByDb.every((n) => n.inx === undefined || n.inx === 0)
    ) {
      const nodeMap = new Map(nodeList.map((n) => [n.id, n] as const));
      const localSorted: Node[] = [];

      nodeOrder.forEach((id) => {
        const node = nodeMap.get(id);

        if (node) localSorted.push(node);
      });

      nodeList.forEach((node) => {
        if (!nodeOrder.includes(node.id)) {
          localSorted.push(node);
        }
      });

      return localSorted;
    }

    return sortedByDb;
  }, [nodeList, nodeOrder]);

  const filterNodesByKeyword = useCallback((nodes: Node[], keyword: string) => {
    const normalizedKeyword = keyword.trim().toLowerCase();

    if (!normalizedKeyword) {
      return nodes;
    }

    return nodes.filter(
      (node) =>
        (node.name && node.name.toLowerCase().includes(normalizedKeyword)) ||
        (node.remark &&
          node.remark.toLowerCase().includes(normalizedKeyword)) ||
        (node.serverIp &&
          node.serverIp.toLowerCase().includes(normalizedKeyword)) ||
        (node.serverIpV4 &&
          node.serverIpV4.toLowerCase().includes(normalizedKeyword)) ||
        (node.serverIpV6 &&
          node.serverIpV6.toLowerCase().includes(normalizedKeyword)),
    );
  }, []);

  const localNodes = useMemo(
    () => sortedNodes.filter((node) => node.isRemote !== 1),
    [sortedNodes],
  );

  const remoteNodes = useMemo(
    () => sortedNodes.filter((node) => node.isRemote === 1),
    [sortedNodes],
  );

  const filteredLocalNodes = useMemo(() => {
    const keywordFiltered = filterNodesByKeyword(
      localNodes,
      localSearchKeyword,
    ).filter((n) => {
      if (
        groupFilter &&
        (groupFilter === NO_GROUP
          ? Boolean(n.group?.trim())
          : n.group?.trim() !== groupFilter)
      ) {
        return false;
      }
      if (statusFilter === "online" && n.connectionStatus !== "online") {
        return false;
      }
      if (statusFilter === "offline" && n.connectionStatus === "online") {
        return false;
      }
      if (
        statusFilter === "attention" &&
        !nodeNeedsAttention(n, monthTraffic[String(n.id)])
      ) {
        return false;
      }

      return true;
    });

    if (nodeFilterMode === "all") {
      return keywordFiltered;
    }

    return keywordFiltered.filter((node) => {
      const expiryMeta = getNodeExpiryMeta(node.expiryTime, node.renewalCycle);

      switch (nodeFilterMode) {
        case "expiringSoon":
          return expiryMeta.state === "expiringSoon";
        case "expired":
          return expiryMeta.state === "expired";
        case "withExpiry":
          return getNodeReminderEnabled(node);
        default:
          return true;
      }
    });
  }, [
    filterNodesByKeyword,
    localNodes,
    localSearchKeyword,
    nodeFilterMode,
    groupFilter,
    statusFilter,
    monthTraffic,
  ]);

  const filteredRemoteNodes = useMemo(
    () => filterNodesByKeyword(remoteNodes, remoteSearchKeyword),
    [filterNodesByKeyword, remoteNodes, remoteSearchKeyword],
  );

  const currentSearchKeyword =
    activeTab === "remote" ? remoteSearchKeyword : localSearchKeyword;

  const setCurrentSearchKeyword =
    activeTab === "remote" ? setRemoteSearchKeyword : setLocalSearchKeyword;

  const displayNodes = useMemo(() => {
    const base =
      activeTab === "remote" ? filteredRemoteNodes : filteredLocalNodes;

    if (sortMode === "manual") return base;
    const copy = [...base];

    copy.sort((a, b) => {
      switch (sortMode) {
        case "cpu_desc":
          return (
            (b.connectionStatus === "online"
              ? (b.systemInfo?.cpuUsage ?? -1)
              : -2) -
            (a.connectionStatus === "online"
              ? (a.systemInfo?.cpuUsage ?? -1)
              : -2)
          );
        case "mem_desc":
          return (
            (b.connectionStatus === "online"
              ? (b.systemInfo?.memoryUsage ?? -1)
              : -2) -
            (a.connectionStatus === "online"
              ? (a.systemInfo?.memoryUsage ?? -1)
              : -2)
          );
        case "traffic_desc":
          return (
            getNodeMonthBytes(monthTraffic[String(b.id)]) -
            getNodeMonthBytes(monthTraffic[String(a.id)])
          );
        case "latency_asc": {
          const la = getNodePrimaryLatencyMs(a) ?? Number.POSITIVE_INFINITY;
          const lb = getNodePrimaryLatencyMs(b) ?? Number.POSITIVE_INFINITY;

          return la - lb;
        }
        case "expiry_asc": {
          const ea =
            a.expiryTime && a.expiryTime > 0
              ? (getNodeExpiryMeta(a.expiryTime, a.renewalCycle).nextDueTime ??
                Number.POSITIVE_INFINITY)
              : Number.POSITIVE_INFINITY;
          const eb =
            b.expiryTime && b.expiryTime > 0
              ? (getNodeExpiryMeta(b.expiryTime, b.renewalCycle).nextDueTime ??
                Number.POSITIVE_INFINITY)
              : Number.POSITIVE_INFINITY;

          return ea - eb;
        }
        case "name_asc":
          return a.name.localeCompare(b.name, "zh-CN");
        default:
          return 0;
      }
    });

    return copy;
  }, [
    activeTab,
    filteredLocalNodes,
    filteredRemoteNodes,
    sortMode,
    monthTraffic,
  ]);

  const localSummary = useMemo(() => {
    let online = 0;
    let offline = 0;
    let attention = 0;
    let totalUp = 0;
    let totalDown = 0;
    let totalMonthBytes = 0;
    let totalTunnels = 0;

    for (const n of localNodes) {
      const m = monthTraffic[String(n.id)];

      if (n.connectionStatus === "online") {
        online++;
        const info = n.systemInfo;

        if (info) {
          totalUp += info.netOutSpeed ?? info.uploadSpeed ?? 0;
          totalDown += info.netInSpeed ?? info.downloadSpeed ?? 0;
        }
      } else {
        offline++;
      }
      if (nodeNeedsAttention(n, m)) attention++;
      totalMonthBytes += getNodeMonthBytes(m);
      const biz = bizCounts.get(n.id);

      if (biz) {
        totalTunnels += biz.tunnels;
      }
    }

    return {
      total: localNodes.length,
      online,
      offline,
      attention,
      totalUp,
      totalDown,
      totalMonthBytes,
      totalTunnels,
    };
  }, [localNodes, monthTraffic, bizCounts]);

  const canBatchUpgrade = true;
  const canUseExpiryFilter = true;
  const hasKeywordSearch = currentSearchKeyword.trim().length > 0;
  const hasActiveFilters =
    nodeFilterMode !== "all" ||
    (activeTab === "local" && statusFilter !== "all");
  const isDisplayFiltered =
    hasKeywordSearch ||
    (canUseExpiryFilter && hasActiveFilters) ||
    (activeTab === "local" && groupFilter !== "") ||
    sortMode !== "manual" ||
    (activeTab === "local" && groupMode !== "none");

  const nodeDisplayGroups = useMemo(() => {
    if (activeTab !== "local" || groupMode === "none") return [];

    return groupItems(
      displayNodes,
      (n) => {
        if (groupMode === "region") {
          const code = (n.region || n.regionDetected || "").trim();

          return code || "__unknown__";
        }

        return n.group?.trim() || "__ungrouped__";
      },
      (key) => {
        if (groupMode === "region") {
          return key === "__unknown__"
            ? tr("未设置地区")
            : nodeRegionLabel(key);
        }

        return key === "__ungrouped__" ? tr("未分组") : key;
      },
    ).sort((a, b) => {
      const aEmpty = a.key.startsWith("__") ? 1 : 0;
      const bEmpty = b.key.startsWith("__") ? 1 : 0;

      return aEmpty - bEmpty || a.title.localeCompare(b.title, "zh-CN");
    });
  }, [activeTab, displayNodes, groupMode, tr]);

  const isGroupedDisplay =
    activeTab === "local" &&
    groupMode !== "none" &&
    viewMode !== "table" &&
    nodeDisplayGroups.length > 0;

  const nodeGroupCollapseIds = nodeDisplayGroups.map(
    (g) => `node:${groupMode}:${g.key}`,
  );
  const allNodeGroupsCollapsed =
    nodeGroupCollapseIds.length > 0 &&
    nodeGroupCollapseIds.every((id) => isGroupCollapsed(id));

  const sortableNodeIds = useMemo(
    () => displayNodes.map((n) => n.id),
    [displayNodes],
  );

  return {
    nodeExpiryStats,
    localNodes,
    currentSearchKeyword,
    setCurrentSearchKeyword,
    displayNodes,
    localSummary,
    canBatchUpgrade,
    canUseExpiryFilter,
    isDisplayFiltered,
    nodeDisplayGroups,
    isGroupedDisplay,
    nodeGroupCollapseIds,
    allNodeGroupsCollapsed,
    sortableNodeIds,
  };
}
