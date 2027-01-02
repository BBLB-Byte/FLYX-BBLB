import type {
  BatchOperationResult,
  ForwardApiItem,
  ForwardDiagnosisApiData,
  ForwardMutationPayload,
} from "../types";

import Network from "../network";

// 转发CRUD操作 - 全部使用POST请求
export const createForward = (data: ForwardMutationPayload) =>
  Network.post("/forward/create", data, { timeout: 300 * 1000 });
export const getForwardList = () =>
  Network.post<ForwardApiItem[]>("/forward/list");
export const updateForward = (data: ForwardMutationPayload) =>
  Network.post("/forward/update", data, { timeout: 120 * 1000 });
export const deleteForward = (id: number) =>
  Network.post("/forward/delete", { id }, { timeout: 120 * 1000 });
export const forceDeleteForward = (id: number) =>
  Network.post("/forward/force-delete", { id }, { timeout: 120 * 1000 });

// 转发服务控制操作 - 通过Java后端接口
export const pauseForwardService = (forwardId: number) =>
  Network.post("/forward/pause", { id: forwardId }, { timeout: 120 * 1000 });
export const resumeForwardService = (forwardId: number) =>
  Network.post("/forward/resume", { id: forwardId }, { timeout: 120 * 1000 });
export const resetForwardFlow = (forwardId: number) =>
  Network.post("/forward/reset-flow", { id: forwardId });

// 转发诊断操作
export const diagnoseForward = (forwardId: number) =>
  Network.post<ForwardDiagnosisApiData>(
    "/forward/diagnose",
    { forwardId },
    { timeout: 120 * 1000 },
  );

// 转发排序操作
export const updateForwardOrder = (data: {
  forwards: Array<{ id: number; inx: number }>;
}) => Network.post("/forward/update-order", data);

export interface ForwardOverviewRow {
  id: number;
  name: string;
  tunnelId: number;
  tunnelName?: string;
  remoteAddr?: string;
  status: number;
  inFlow: number;
  outFlow: number;
}

export interface ForwardOverview {
  totalCount: number;
  activeCount: number;
  pausedCount: number;
  totalInFlow: number;
  totalOutFlow: number;
  topForwards: ForwardOverviewRow[];
  recentForwards: ForwardOverviewRow[];
  pausedForwards: ForwardOverviewRow[];
}

export const getForwardOverview = () =>
  Network.post<ForwardOverview>("/forward/overview");

export const batchDeleteForwards = (ids: number[]) =>
  Network.post<BatchOperationResult>("/forward/batch-delete", { ids });
export const batchPauseForwards = (ids: number[]) =>
  Network.post<BatchOperationResult>("/forward/batch-pause", { ids });
export const batchResumeForwards = (ids: number[]) =>
  Network.post<BatchOperationResult>("/forward/batch-resume", { ids });
export const batchRedeployForwards = (ids: number[]) =>
  Network.post<BatchOperationResult>("/forward/batch-redeploy", { ids });
export const batchChangeTunnel = (data: {
  forwardIds: number[];
  targetTunnelId: number;
}) => Network.post<BatchOperationResult>("/forward/batch-change-tunnel", data);
