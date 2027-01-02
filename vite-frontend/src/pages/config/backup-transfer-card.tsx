import { useRef, useState } from "react";
import toast from "react-hot-toast";

import { exportBackup, importBackup } from "@/api";
import { useI18n } from "@/i18n";
import { Button } from "@/shadcn-bridge/heroui/button";
import { Checkbox } from "@/shadcn-bridge/heroui/checkbox";
import {
  Modal,
  ModalBody,
  ModalContent,
  ModalFooter,
  ModalHeader,
} from "@/shadcn-bridge/heroui/modal";
import { BACKUP_TYPE_OPTIONS, BACKUP_TYPE_VALUES } from "@/pages/config/model";
import { ConfigCard, Field } from "@/pages/config/section";

/** 备份与恢复 → 本地 JSON 备份：导出 / 导入选择弹窗与文件处理。 */
export function BackupTransferCard() {
  const { t: tr } = useI18n();
  const [exportTypes, setExportTypes] = useState<string[]>([]);
  const [importTypes, setImportTypes] = useState<string[]>([]);
  const [exporting, setExporting] = useState(false);
  const [importing, setImporting] = useState(false);
  const [exportSelectorOpen, setExportSelectorOpen] = useState(false);
  const [importSelectorOpen, setImportSelectorOpen] = useState(false);
  const [importFileName, setImportFileName] = useState("");
  const backupFileInputRef = useRef<HTMLInputElement>(null);

  const handleExport = async () => {
    if (exportTypes.length === 0) {
      toast.error("请至少选择一种数据类型");

      return;
    }
    setExporting(true);
    try {
      await exportBackup(exportTypes);
      toast.success("导出成功");
      setExportSelectorOpen(false);
    } catch {
      toast.error("导出失败，请重试");
    } finally {
      setExporting(false);
    }
  };

  const triggerImportFilePicker = () => {
    if (importTypes.length === 0) {
      toast.error("请先选择要导入的数据类型");

      return;
    }

    setImportSelectorOpen(false);
    requestAnimationFrame(() => backupFileInputRef.current?.click());
  };

  const handleFileChange = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];

    if (!file) return;

    if (importTypes.length === 0) {
      toast.error("请先选择要导入的数据类型");

      return;
    }

    setImportFileName(file.name);
    setImporting(true);

    try {
      const text = await file.text();
      const data = JSON.parse(text);

      const response = await importBackup({
        types: importTypes,
        ...data,
      });

      if (response.code === 0) {
        const summary = BACKUP_TYPE_OPTIONS.filter((option) =>
          importTypes.includes(option.value),
        )
          .flatMap((option) => {
            const count = response.data?.[option.importedKey];

            if (
              typeof count !== "number" ||
              !Number.isInteger(count) ||
              count < 0
            )
              return [];

            const label = tr(option.label);

            return [tr("{label} {count}", { label, count })];
          })
          .join(tr("、"));

        toast.success(
          summary ? tr("导入成功：{summary}", { summary }) : tr("导入成功"),
        );
        setImportTypes([]);
        setImportFileName("");
      } else {
        toast.error("导入失败: " + response.msg);
      }
    } catch {
      toast.error("导入失败，请检查文件格式");
    } finally {
      setImporting(false);
      if (backupFileInputRef.current) {
        backupFileInputRef.current.value = "";
      }
    }
  };

  const toggleTypeSelection = (
    type: string,
    setTypes: React.Dispatch<React.SetStateAction<string[]>>,
  ) => {
    setTypes((prev) =>
      prev.includes(type)
        ? prev.filter((item) => item !== type)
        : [...prev, type],
    );
  };

  const isAllTypesSelected = (types: string[]) =>
    BACKUP_TYPE_VALUES.every((type) => types.includes(type));

  const renderTypeSelection = (
    label: string,
    selectedTypes: string[],
    setTypes: React.Dispatch<React.SetStateAction<string[]>>,
  ) => {
    const allSelected = isAllTypesSelected(selectedTypes);

    return (
      <div className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <span className="text-sm font-medium text-default-700">{label}</span>
          <div className="flex items-center gap-2">
            <Button
              size="sm"
              variant="flat"
              onPress={() =>
                setTypes(allSelected ? [] : [...BACKUP_TYPE_VALUES])
              }
            >
              {allSelected ? tr("取消全选") : tr("全选")}
            </Button>
            <Button size="sm" variant="light" onPress={() => setTypes([])}>
              {tr("清空")}
            </Button>
          </div>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
          {BACKUP_TYPE_OPTIONS.map((option) => {
            const isSelected = selectedTypes.includes(option.value);

            return (
              <button
                key={option.value}
                aria-pressed={isSelected}
                className={`w-full cursor-pointer rounded-md border px-3 py-2 text-left transition-colors ${
                  isSelected
                    ? "border-foreground"
                    : "border-divider hover:bg-default-50"
                }`}
                type="button"
                onClick={() => toggleTypeSelection(option.value, setTypes)}
              >
                <div className="flex items-center gap-3">
                  <Checkbox
                    classNames={{
                      base: "pointer-events-none",
                    }}
                    color="primary"
                    isSelected={isSelected}
                    size="md"
                  />
                  <span
                    className={`font-medium ${
                      isSelected
                        ? "text-default-900 dark:text-default-100"
                        : "text-default-700 dark:text-default-500"
                    }`}
                  >
                    {tr(option.label)}
                  </span>
                </div>
              </button>
            );
          })}
        </div>
      </div>
    );
  };

  return (
    <>
      <ConfigCard title={tr("本地 JSON 备份")}>
        <Field
          inline
          help={`${exportTypes.length} / ${BACKUP_TYPE_VALUES.length}`}
          label={tr("导出数据")}
        >
          <Button
            isLoading={exporting}
            size="sm"
            variant="flat"
            onPress={() => setExportSelectorOpen(true)}
          >
            {exporting ? tr("导出中...") : tr("选择并导出")}
          </Button>
        </Field>

        <input
          ref={backupFileInputRef}
          accept=".json"
          className="hidden"
          type="file"
          onChange={handleFileChange}
        />
        <div className="border-t border-divider/70 pt-3">
          <Field
            inline
            help={
              importFileName
                ? importFileName
                : `${importTypes.length} / ${BACKUP_TYPE_VALUES.length}`
            }
            label={tr("导入数据")}
          >
            <Button
              isLoading={importing}
              size="sm"
              variant="flat"
              onPress={() => setImportSelectorOpen(true)}
            >
              {importing ? tr("导入中...") : tr("选择并导入")}
            </Button>
          </Field>
        </div>
      </ConfigCard>

      <Modal
        classNames={{
          base: "!w-[calc(100%-32px)] !mx-auto sm:!w-full overflow-hidden",
        }}
        isOpen={exportSelectorOpen}
        onOpenChange={setExportSelectorOpen}
      >
        <ModalContent>
          {(onClose) => (
            <>
              <ModalHeader>{tr("选择导出内容")}</ModalHeader>
              <ModalBody>
                {renderTypeSelection(
                  tr("导出内容"),
                  exportTypes,
                  setExportTypes,
                )}
              </ModalBody>
              <ModalFooter>
                <Button variant="light" onPress={onClose}>
                  {tr("取消")}
                </Button>
                <Button
                  color="primary"
                  isLoading={exporting}
                  onPress={handleExport}
                >
                  {exporting ? tr("导出中...") : tr("导出")}
                </Button>
              </ModalFooter>
            </>
          )}
        </ModalContent>
      </Modal>

      <Modal
        classNames={{
          base: "!w-[calc(100%-32px)] !mx-auto sm:!w-full overflow-hidden",
        }}
        isOpen={importSelectorOpen}
        onOpenChange={setImportSelectorOpen}
      >
        <ModalContent>
          {(onClose) => (
            <>
              <ModalHeader>{tr("选择导入内容")}</ModalHeader>
              <ModalBody>
                {renderTypeSelection(
                  tr("导入内容"),
                  importTypes,
                  setImportTypes,
                )}
              </ModalBody>
              <ModalFooter>
                <Button variant="light" onPress={onClose}>
                  {tr("取消")}
                </Button>
                <Button
                  color="primary"
                  isDisabled={importTypes.length === 0}
                  onPress={triggerImportFilePicker}
                >
                  {tr("下一步选择文件")}
                </Button>
              </ModalFooter>
            </>
          )}
        </ModalContent>
      </Modal>
    </>
  );
}
