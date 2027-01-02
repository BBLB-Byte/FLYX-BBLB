import type {
  ServiceMonitorApiItem,
  ServiceMonitorResultApiItem,
} from "@/api/types";

import { Play, RefreshCw } from "lucide-react";

import { formatDateTime } from "@/pages/node/monitor-widgets";
import { Button } from "@/shadcn-bridge/heroui/button";
import {
  Modal,
  ModalBody,
  ModalContent,
  ModalHeader,
} from "@/shadcn-bridge/heroui/modal";
import { Select, SelectItem } from "@/shadcn-bridge/heroui/select";

interface MonitorResultsModalProps {
  isOpen: boolean;
  onClose: () => void;
  monitor: ServiceMonitorApiItem | null;
  nodeMap: ReadonlyMap<number, { name?: string }>;
  results: ServiceMonitorResultApiItem[];
  limit: number;
  onLimitChange: (limit: number) => void;
  loading: boolean;
  onRefresh: () => void;
  onRun: (monitorId: number) => void;
}

/** 服务监控的历史检查记录弹窗。 */
export function MonitorResultsModal({
  isOpen,
  onClose,
  monitor,
  nodeMap,
  results,
  limit,
  onLimitChange,
  loading,
  onRefresh,
  onRun,
}: MonitorResultsModalProps) {
  const monitorId = monitor?.id ?? null;

  return (
    <Modal isOpen={isOpen} scrollBehavior="inside" size="xl" onClose={onClose}>
      <ModalContent>
        <ModalHeader
          closable
          className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between"
        >
          <div className="min-w-0">
            <div className="text-base font-semibold truncate">
              监控记录
              {monitor?.name ? ` - ${monitor.name}` : ""}
            </div>
            {monitor?.nodeId && monitor.nodeId > 0 ? (
              <div className="text-xs text-default-500 truncate">
                服务器: {nodeMap.get(monitor.nodeId)?.name || monitor.nodeId}
              </div>
            ) : (
              <div className="text-xs text-default-500 truncate">面板执行</div>
            )}

            {results.length > 0 ? (
              <div className="text-xs text-default-500 truncate">
                最新检查:{" "}
                <span className="font-mono">
                  {formatDateTime(results[0].timestamp)}
                </span>
              </div>
            ) : null}
          </div>
          {monitorId != null ? (
            <div className="flex shrink-0 items-center gap-2">
              <Select
                className="w-28"
                selectedKeys={[String(limit)]}
                onSelectionChange={(keys) => {
                  const v = Number(Array.from(keys)[0]);

                  if (v > 0) onLimitChange(v);
                }}
              >
                <SelectItem key="20">20条</SelectItem>
                <SelectItem key="50">50条</SelectItem>
                <SelectItem key="100">100条</SelectItem>
                <SelectItem key="200">200条</SelectItem>
              </Select>
              <Button size="sm" variant="flat" onPress={() => onRun(monitorId)}>
                <Play className="w-4 h-4 mr-1" />
                检查
              </Button>
              <Button
                isLoading={loading}
                size="sm"
                variant="flat"
                onPress={onRefresh}
              >
                <RefreshCw className="w-4 h-4 mr-1" />
                刷新
              </Button>
            </div>
          ) : null}
        </ModalHeader>
        <ModalBody>
          {loading ? (
            <div className="flex justify-center py-10">
              <RefreshCw className="w-6 h-6 animate-spin" />
            </div>
          ) : results.length > 0 ? (
            <div className="divide-y divide-divider">
              {results.map((r) => (
                <div key={r.id} className="py-2">
                  <div className="flex items-center gap-2 text-sm">
                    <span
                      className={`h-2 w-2 shrink-0 rounded-full ${r.success === 1 ? "bg-success" : "bg-danger"}`}
                      title={r.success === 1 ? "成功" : "失败"}
                    />
                    <span className="font-mono text-xs text-default-600">
                      {formatDateTime(r.timestamp)}
                    </span>
                    <span className="ml-auto font-mono text-xs">
                      {Number.isFinite(r.latencyMs)
                        ? `${r.latencyMs.toFixed(0)}ms`
                        : "-"}
                    </span>
                    <span
                      className={`w-8 text-right text-xs ${r.success === 1 ? "text-default-500" : "text-danger"}`}
                    >
                      {r.success === 1 ? "成功" : "失败"}
                    </span>
                  </div>
                  {r.errorMessage && (
                    <div className="mt-0.5 break-all pl-4 text-xs text-danger">
                      {r.errorMessage}
                    </div>
                  )}
                </div>
              ))}
            </div>
          ) : (
            <div className="text-center py-10 text-default-500">
              暂无监控记录
            </div>
          )}
        </ModalBody>
      </ModalContent>
    </Modal>
  );
}
