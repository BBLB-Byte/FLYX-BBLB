import type { Forward, ImportFormat } from "@/pages/forward/types";

import { useState } from "react";
import toast from "react-hot-toast";

import { createForward } from "@/api";
import { copyWithToast } from "@/utils/clipboard";
import {
  convertNyItemToForwardInput,
  parseNyFormatData,
  parsePipeImportLine,
} from "@/pages/forward/import-format";
import {
  buildForwardImportResult,
  failedForwardImportResult,
  type ForwardImportResult,
} from "@/pages/forward/import-result";

/**
 * State and handlers behind the forward page's export / import dialogs.
 * Export writes `remoteAddr|name|inPort` lines for one tunnel; import accepts
 * that format or the ny format and reports a per-line result.
 */
export function useForwardImportExport(
  sortedForwards: Forward[],
  refreshForwardList: (lod?: boolean) => Promise<void>,
) {
  // 导出相关状态
  const [exportModalOpen, setExportModalOpen] = useState(false);
  const [exportData, setExportData] = useState("");
  const [exportLoading, setExportLoading] = useState(false);
  const [selectedTunnelForExport, setSelectedTunnelForExport] = useState<
    number | null
  >(null);

  // 导入相关状态
  const [importModalOpen, setImportModalOpen] = useState(false);
  const [importData, setImportData] = useState("");
  const [importLoading, setImportLoading] = useState(false);
  const [importFormat, setImportFormat] = useState<ImportFormat>("flyx-bblb");
  const [selectedTunnelForImport, setSelectedTunnelForImport] = useState<
    number | null
  >(null);
  const [importResults, setImportResults] = useState<ForwardImportResult[]>([]);

  // 复制到剪贴板
  const copyToClipboard = async (text: string, label: string = "内容") => {
    await copyWithToast(text, `已复制${label}`);
  };
  // 导出规则数据
  const handleExport = () => {
    setSelectedTunnelForExport(null);
    setExportData("");
    setExportModalOpen(true);
  };

  // 执行导出
  const executeExport = () => {
    if (!selectedTunnelForExport) {
      toast.error("请选择要导出的隧道");

      return;
    }

    setExportLoading(true);

    try {
      // 获取要导出的规则列表
      const forwardsToExport = sortedForwards.filter(
        (forward) => forward.tunnelId === selectedTunnelForExport,
      );

      if (forwardsToExport.length === 0) {
        toast.error("所选隧道没有规则数据");
        setExportLoading(false);

        return;
      }

      // 格式化导出数据：remoteAddr|name|inPort
      const exportLines = forwardsToExport.map((forward) => {
        return `${forward.remoteAddr}|${forward.name}|${forward.inPort}`;
      });

      const exportText = exportLines.join("\n");

      setExportData(exportText);
    } catch {
      toast.error("导出失败");
    } finally {
      setExportLoading(false);
    }
  };

  // 复制导出数据
  const copyExportData = async () => {
    await copyToClipboard(exportData, "规则数据");
  };

  // 导入规则数据
  const handleImport = () => {
    setImportData("");
    setImportResults([]);
    setSelectedTunnelForImport(null);
    setImportModalOpen(true);
  };

  // 执行导入
  const executeImport = async () => {
    if (!importData.trim()) {
      toast.error("请输入要导入的数据");

      return;
    }

    if (!selectedTunnelForImport) {
      toast.error("请选择要导入的隧道");

      return;
    }

    setImportLoading(true);
    setImportResults([]);

    try {
      const appendResult = (result: ForwardImportResult) => {
        setImportResults((prev) => [result, ...prev]);
      };

      if (importFormat === "ny") {
        const parsedItems = parseNyFormatData(importData);

        if (parsedItems.length === 0) {
          toast.error("未解析到有效的ny格式数据");

          setImportLoading(false);

          return;
        }

        for (const item of parsedItems) {
          const lineNumber = item.startLine;
          const location = { endLine: item.endLine, ordinal: item.ordinal };

          if (item.error) {
            appendResult(
              failedForwardImportResult(
                lineNumber,
                item.line,
                item.error || "解析失败",
                undefined,
                location,
              ),
            );

            continue;
          }

          if (!item.parsed) {
            appendResult(
              failedForwardImportResult(
                lineNumber,
                item.line,
                "解析失败",
                undefined,
                location,
              ),
            );

            continue;
          }

          const parsedNyItem = item.parsed;
          const nyForwardInput = convertNyItemToForwardInput(parsedNyItem);
          const successMessage = `创建成功 (${parsedNyItem.dest.length}个目标)`;

          try {
            const response = await createForward({
              name: nyForwardInput.name,
              tunnelId: selectedTunnelForImport,
              inPort: nyForwardInput.inPort,
              remoteAddr: nyForwardInput.remoteAddr,
              strategy: nyForwardInput.strategy,
            });

            appendResult(
              buildForwardImportResult(
                lineNumber,
                item.line,
                nyForwardInput.name,
                response,
                successMessage,
                location,
              ),
            );
          } catch {
            appendResult(
              failedForwardImportResult(
                lineNumber,
                item.line,
                "网络错误，创建失败",
                nyForwardInput.name,
                location,
              ),
            );
          }
        }
      } else {
        const rawLines = importData.split(/\r?\n/);

        for (let lineIndex = 0; lineIndex < rawLines.length; lineIndex++) {
          const line = rawLines[lineIndex].trim();

          if (!line) continue;

          const lineNumber = lineIndex + 1;
          const parsedLine = parsePipeImportLine(line);

          if (parsedLine.error) {
            appendResult(
              failedForwardImportResult(
                lineNumber,
                line,
                parsedLine.error,
                parsedLine.name || undefined,
              ),
            );
            continue;
          }

          const ruleName = parsedLine.name;

          try {
            const response = await createForward({
              name: ruleName,
              tunnelId: selectedTunnelForImport,
              inPort: parsedLine.inPort,
              remoteAddr: parsedLine.remoteAddr,
              strategy: "fifo",
            });

            appendResult(
              buildForwardImportResult(
                lineNumber,
                line,
                ruleName,
                response,
                "创建成功",
              ),
            );
          } catch {
            appendResult(
              failedForwardImportResult(
                lineNumber,
                line,
                "网络错误，创建失败",
                ruleName,
              ),
            );
          }
        }
      }

      toast.success("导入执行完成");

      await refreshForwardList(false);
    } catch {
      toast.error("导入过程中发生错误");
    } finally {
      setImportLoading(false);
    }
  };

  return {
    exportModalOpen,
    setExportModalOpen,
    exportData,
    setExportData,
    exportLoading,
    setExportLoading,
    selectedTunnelForExport,
    setSelectedTunnelForExport,
    importModalOpen,
    setImportModalOpen,
    importData,
    setImportData,
    importLoading,
    setImportLoading,
    importFormat,
    setImportFormat,
    selectedTunnelForImport,
    setSelectedTunnelForImport,
    importResults,
    setImportResults,
    handleExport,
    executeExport,
    copyExportData,
    handleImport,
    executeImport,
  };
}
