import type { BatchOperationFailure } from "@/api/types";

import { useCallback, useState } from "react";
import toast from "react-hot-toast";

import { invalidatePageCache } from "@/hooks/use-cached-state";
import {
  executeForwardBatchChangeTunnel,
  executeForwardBatchDelete,
  executeForwardBatchRedeploy,
  executeForwardBatchToggleService,
} from "@/pages/forward/batch-actions";
import {
  type BatchProgressState,
  type BatchResultModalState,
  EMPTY_BATCH_RESULT_MODAL_STATE,
} from "@/pages/forward/types";

interface ForwardBatchActionsOptions {
  selectedIds: Set<number>;
  /** Clears the selection and leaves select mode. */
  clearSelection: () => void;
  refreshForwardList: (lod?: boolean) => Promise<unknown> | unknown;
  batchTargetTunnelId: number | null;
  setBatchTargetTunnelId: (id: number | null) => void;
  setBatchDeleteModalOpen: (open: boolean) => void;
  setBatchChangeTunnelModalOpen: (open: boolean) => void;
}

interface BatchOutcome {
  failureDetails?: BatchOperationFailure[];
  resultSummary?: string;
  resultTitle?: string;
  toastMessage: string;
  toastVariant: "success" | "error";
}

/** 转发规则页的批量操作：删除、启停、重新下发与更换隧道。 */
export function useForwardBatchActions({
  selectedIds,
  clearSelection,
  refreshForwardList,
  batchTargetTunnelId,
  setBatchTargetTunnelId,
  setBatchDeleteModalOpen,
  setBatchChangeTunnelModalOpen,
}: ForwardBatchActionsOptions) {
  const [batchLoading, setBatchLoading] = useState(false);
  const [batchProgress, setBatchProgress] = useState<BatchProgressState>({
    active: false,
    label: "",
    percent: 0,
  });
  const [batchResultModal, setBatchResultModal] =
    useState<BatchResultModalState>(EMPTY_BATCH_RESULT_MODAL_STATE);

  const presentBatchOutcome = useCallback((outcome: BatchOutcome) => {
    const failureDetails = outcome.failureDetails || [];

    if (failureDetails.length > 0) {
      setBatchResultModal({
        failures: failureDetails,
        open: true,
        summary: outcome.resultSummary || outcome.toastMessage,
        title: outcome.resultTitle || "批量操作结果",
      });

      return;
    }

    if (outcome.toastVariant === "success") {
      toast.success(outcome.toastMessage);
    } else {
      toast.error(outcome.toastMessage);
    }
  }, []);

  const handleBatchDelete = async () => {
    if (selectedIds.size === 0) return;
    setBatchLoading(true);
    setBatchProgress({
      active: true,
      label: `正在删除 ${selectedIds.size} 项规则...`,
      percent: 30,
    });
    try {
      const outcome = await executeForwardBatchDelete(Array.from(selectedIds));

      presentBatchOutcome(outcome);

      if (outcome.shouldRefresh) {
        invalidatePageCache("relay-lines", "inbound", "admin-overview");
        setBatchProgress({
          active: true,
          label: outcome.progressLabel || "正在刷新规则列表...",
          percent: outcome.progressPercent ?? 75,
        });
        clearSelection();
        if (outcome.closeDeleteModal) {
          setBatchDeleteModalOpen(false);
        }
        await refreshForwardList(false);
      }
    } finally {
      setBatchProgress({ active: false, label: "", percent: 0 });
      setBatchLoading(false);
    }
  };

  const handleBatchToggleService = async (enable: boolean) => {
    if (selectedIds.size === 0) return;
    setBatchLoading(true);
    setBatchProgress({
      active: true,
      label: `正在${enable ? "启用" : "停用"} ${selectedIds.size} 项规则...`,
      percent: 30,
    });
    try {
      const outcome = await executeForwardBatchToggleService(
        Array.from(selectedIds),
        enable,
      );

      if (outcome.toastVariant === "success") {
        toast.success(outcome.toastMessage);
      } else {
        toast.error(outcome.toastMessage);
      }

      if (outcome.shouldRefresh) {
        invalidatePageCache("relay-lines", "inbound", "admin-overview");
        setBatchProgress({
          active: true,
          label: outcome.progressLabel || "正在刷新规则列表...",
          percent: outcome.progressPercent ?? 75,
        });
        clearSelection();
        await refreshForwardList(false);
      }
    } finally {
      setBatchProgress({ active: false, label: "", percent: 0 });
      setBatchLoading(false);
    }
  };

  const handleBatchRedeploy = async () => {
    if (selectedIds.size === 0) return;
    setBatchLoading(true);
    setBatchProgress({
      active: true,
      label: `正在重新下发 ${selectedIds.size} 项规则...`,
      percent: 30,
    });
    try {
      const outcome = await executeForwardBatchRedeploy(
        Array.from(selectedIds),
      );

      if (outcome.toastVariant === "success") {
        toast.success(outcome.toastMessage);
      } else {
        toast.error(outcome.toastMessage);
      }

      if (outcome.shouldRefresh) {
        setBatchProgress({
          active: true,
          label: outcome.progressLabel || "正在刷新规则列表...",
          percent: outcome.progressPercent ?? 75,
        });
        clearSelection();
        await refreshForwardList(false);
      }
    } finally {
      setBatchProgress({ active: false, label: "", percent: 0 });
      setBatchLoading(false);
    }
  };

  const handleBatchChangeTunnel = async () => {
    if (selectedIds.size === 0 || !batchTargetTunnelId) return;
    setBatchLoading(true);
    setBatchProgress({
      active: true,
      label: `正在为 ${selectedIds.size} 项规则切换隧道...`,
      percent: 30,
    });
    try {
      const outcome = await executeForwardBatchChangeTunnel(
        Array.from(selectedIds),
        batchTargetTunnelId,
      );

      if (outcome.toastVariant === "success") {
        toast.success(outcome.toastMessage);
      } else {
        toast.error(outcome.toastMessage);
      }

      if (outcome.shouldRefresh) {
        invalidatePageCache("relay-lines", "inbound", "admin-overview");
        setBatchProgress({
          active: true,
          label: outcome.progressLabel || "正在刷新规则列表...",
          percent: outcome.progressPercent ?? 75,
        });
        clearSelection();
        if (outcome.closeChangeTunnelModal) {
          setBatchChangeTunnelModalOpen(false);
        }
        if (outcome.resetTargetTunnel) {
          setBatchTargetTunnelId(null);
        }
        await refreshForwardList(false);
      }
    } finally {
      setBatchProgress({ active: false, label: "", percent: 0 });
      setBatchLoading(false);
    }
  };

  return {
    batchLoading,
    batchProgress,
    batchResultModal,
    setBatchResultModal,
    handleBatchDelete,
    handleBatchToggleService,
    handleBatchRedeploy,
    handleBatchChangeTunnel,
  };
}
