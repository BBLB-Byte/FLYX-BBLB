import type { ServiceMonitorLimitsApiData } from "@/api/types";
import type { Dispatch, SetStateAction } from "react";

import { Input } from "@/shadcn-bridge/heroui/input";
import {
  Modal,
  ModalBody,
  ModalContent,
  ModalFooter,
  ModalHeader,
} from "@/shadcn-bridge/heroui/modal";
import { Select, SelectItem } from "@/shadcn-bridge/heroui/select";
import { Switch } from "@/shadcn-bridge/heroui/switch";
import { Button } from "@/shadcn-bridge/heroui/button";

export interface MonitorFormState {
  name: string;
  type: "tcp" | "icmp";
  target: string;
  intervalSec: number;
  timeoutSec: number;
  nodeId: number;
  enabled: boolean;
}

interface MonitorEditModalProps {
  isOpen: boolean;
  onClose: () => void;
  editing: boolean;
  form: MonitorFormState;
  setForm: Dispatch<SetStateAction<MonitorFormState>>;
  onlineNodes: Array<{ id: number; name: string }>;
  limits: ServiceMonitorLimitsApiData;
  submitting: boolean;
  onSubmit: () => void;
}

/** 服务监控的新建 / 编辑弹窗。 */
export function MonitorEditModal({
  isOpen,
  onClose,
  editing,
  form,
  setForm,
  onlineNodes,
  limits,
  submitting,
  onSubmit,
}: MonitorEditModalProps) {
  return (
    <Modal isOpen={isOpen} onClose={onClose}>
      <ModalContent>
        <ModalHeader>{editing ? "编辑监控" : "添加监控"}</ModalHeader>
        <ModalBody className="space-y-4">
          <Input
            label="名称"
            placeholder="例如: Google DNS"
            value={form.name}
            onChange={(e) => setForm((f) => ({ ...f, name: e.target.value }))}
          />
          <Select
            label="类型"
            selectedKeys={[form.type]}
            onSelectionChange={(keys) => {
              const nextType = Array.from(keys)[0] as "tcp" | "icmp";

              setForm((f) => {
                let nextNodeId = f.nodeId;

                if (nextType === "icmp" && (!nextNodeId || nextNodeId <= 0)) {
                  nextNodeId = onlineNodes.length > 0 ? onlineNodes[0].id : 0;
                }

                return {
                  ...f,
                  type: nextType,
                  nodeId: nextNodeId,
                };
              });
            }}
          >
            <SelectItem key="tcp">TCP</SelectItem>
            <SelectItem key="icmp">ICMP Ping</SelectItem>
          </Select>
          <Input
            label="目标"
            placeholder={
              form.type === "icmp"
                ? "例如: 8.8.8.8 或 1.1.1.1"
                : "例如: 8.8.8.8:53"
            }
            value={form.target}
            onChange={(e) => setForm((f) => ({ ...f, target: e.target.value }))}
          />
          <div className="grid grid-cols-2 gap-4">
            <Input
              description={`最小 ${limits.minIntervalSec}s（扫描周期 ${limits.checkerScanIntervalSec}s）`}
              errorMessage={
                form.intervalSec < limits.minIntervalSec
                  ? `不能小于 ${limits.minIntervalSec}s`
                  : undefined
              }
              isInvalid={form.intervalSec < limits.minIntervalSec}
              label="检查间隔(秒)"
              type="number"
              value={String(form.intervalSec)}
              onChange={(e) =>
                setForm((f) => ({
                  ...f,
                  intervalSec:
                    Number(e.target.value) || limits.defaultIntervalSec,
                }))
              }
            />
            <Input
              description={`范围 ${limits.minTimeoutSec}-${limits.maxTimeoutSec}s`}
              errorMessage={
                form.timeoutSec < limits.minTimeoutSec ||
                form.timeoutSec > limits.maxTimeoutSec
                  ? `需在 ${limits.minTimeoutSec}-${limits.maxTimeoutSec}s 范围内`
                  : undefined
              }
              isInvalid={
                form.timeoutSec < limits.minTimeoutSec ||
                form.timeoutSec > limits.maxTimeoutSec
              }
              label="超时时间(秒)"
              type="number"
              value={String(form.timeoutSec)}
              onChange={(e) =>
                setForm((f) => ({
                  ...f,
                  timeoutSec:
                    Number(e.target.value) || limits.defaultTimeoutSec,
                }))
              }
            />
          </div>
          <Select
            label="执行服务器"
            selectedKeys={
              form.type === "icmp"
                ? form.nodeId
                  ? [String(form.nodeId)]
                  : []
                : form.nodeId
                  ? [String(form.nodeId)]
                  : ["0"]
            }
            onSelectionChange={(keys) =>
              setForm((f) => ({
                ...f,
                nodeId: Number(Array.from(keys)[0]),
              }))
            }
          >
            {form.type !== "icmp" && <SelectItem key="0">面板执行</SelectItem>}
            {onlineNodes.map((node) => (
              <SelectItem key={String(node.id)}>{node.name}</SelectItem>
            ))}
          </Select>
          <div className="flex items-center gap-2">
            <Switch
              isSelected={form.enabled}
              onValueChange={(v) => setForm((f) => ({ ...f, enabled: v }))}
            />
            <span className="text-sm">启用</span>
          </div>
        </ModalBody>
        <ModalFooter>
          <Button variant="light" onPress={onClose}>
            取消
          </Button>
          <Button color="primary" isLoading={submitting} onPress={onSubmit}>
            {editing ? "更新" : "创建"}
          </Button>
        </ModalFooter>
      </ModalContent>
    </Modal>
  );
}
