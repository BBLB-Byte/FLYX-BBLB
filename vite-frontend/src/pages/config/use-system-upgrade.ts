import type {
  SystemUpgradeCheckApiData,
  SystemUpgradeReleaseApiItem,
  SystemUpgradeVersionApiData,
} from "@/api/types";
import type { UpdateReleaseChannel } from "@/utils/version-update";

import { useCallback, useRef, useState } from "react";
import toast from "react-hot-toast";

import {
  checkSystemUpgrade,
  getSystemUpgradeVersion,
  runSystemUpgrade,
} from "@/api";

/**
 * State and actions for 设置 → 系统与升级: version info, update check and the
 * panel self-upgrade request. Rendering stays in the page and its modal.
 */
export function useSystemUpgrade(updateChannel: UpdateReleaseChannel) {
  const [systemUpgradeInfo, setSystemUpgradeInfo] =
    useState<SystemUpgradeVersionApiData | null>(null);
  const [systemUpgradeLoading, setSystemUpgradeLoading] = useState(true);
  const [systemUpgradeChecking, setSystemUpgradeChecking] = useState(false);
  const [systemUpgradeExecuting, setSystemUpgradeExecuting] = useState(false);
  const [systemUpgradeModalOpen, setSystemUpgradeModalOpen] = useState(false);
  const [systemUpgradeReleases, setSystemUpgradeReleases] = useState<
    SystemUpgradeReleaseApiItem[]
  >([]);
  const [systemUpgradeCheckedChannel, setSystemUpgradeCheckedChannel] =
    useState<UpdateReleaseChannel | null>(null);
  const [systemUpgradeSelectedVersion, setSystemUpgradeSelectedVersion] =
    useState("");

  const systemUpgradeReleasesMatchChannel =
    systemUpgradeCheckedChannel === updateChannel;
  const systemUpgradeHasConfirmedUpdate = Boolean(
    systemUpgradeInfo?.hasUpdate &&
      systemUpgradeReleasesMatchChannel &&
      systemUpgradeReleases.length > 0,
  );
  const canTriggerSystemUpgrade = Boolean(
    !systemUpgradeLoading &&
      !systemUpgradeChecking &&
      !systemUpgradeExecuting &&
      systemUpgradeInfo?.capability.capable === true,
  );
  const canOpenSystemUpgradeModal = Boolean(
    systemUpgradeInfo?.capability.capable &&
      systemUpgradeHasConfirmedUpdate &&
      !systemUpgradeLoading &&
      !systemUpgradeChecking &&
      !systemUpgradeExecuting,
  );

  const loadRequestIdRef = useRef(0);
  const checkRequestIdRef = useRef(0);

  const loadSystemUpgradeInfo = useCallback(
    async (channel: UpdateReleaseChannel = updateChannel) => {
      const requestId = ++loadRequestIdRef.current;

      setSystemUpgradeLoading(true);
      try {
        const response = await getSystemUpgradeVersion();

        if (requestId !== loadRequestIdRef.current) return;
        if (response.code === 0 && response.data) {
          setSystemUpgradeInfo({
            ...response.data,
            channel,
            hasUpdate:
              response.data.channel === channel
                ? response.data.hasUpdate
                : false,
            latestVersion:
              response.data.channel === channel
                ? response.data.latestVersion
                : "",
          });
        } else {
          setSystemUpgradeInfo(null);
        }
      } catch {
        if (requestId !== loadRequestIdRef.current) return;
        setSystemUpgradeInfo(null);
      } finally {
        if (requestId === loadRequestIdRef.current) {
          setSystemUpgradeLoading(false);
        }
      }
    },
    [updateChannel],
  );

  const handleCheckSystemUpgrade = useCallback(async () => {
    const channel = updateChannel;
    const requestId = ++checkRequestIdRef.current;

    setSystemUpgradeChecking(true);
    try {
      const response = await checkSystemUpgrade(channel);

      if (requestId !== checkRequestIdRef.current) return false;
      if (response.code === 0 && response.data) {
        const data = response.data as SystemUpgradeCheckApiData;

        setSystemUpgradeInfo(data);
        setSystemUpgradeReleases(data.releases || []);
        setSystemUpgradeCheckedChannel(channel);
        setSystemUpgradeSelectedVersion("");
        if (data.latestVersion && !data.hasUpdate) {
          toast.success("当前已是最新版本");

          return false;
        }
        if (data.latestVersion) {
          toast.success(`已检查到最新版本 ${data.latestVersion}`);
        } else {
          toast.error("未获取到可用版本");
        }

        return Boolean(
          data.capability.capable && data.hasUpdate && data.releases?.length,
        );
      } else {
        setSystemUpgradeReleases([]);
        setSystemUpgradeCheckedChannel(null);
        toast.error(response.msg || "检查更新失败");
      }
    } catch {
      if (requestId !== checkRequestIdRef.current) return false;
      setSystemUpgradeReleases([]);
      setSystemUpgradeCheckedChannel(null);
      toast.error("检查更新失败，请重试");
    } finally {
      if (requestId === checkRequestIdRef.current) {
        setSystemUpgradeChecking(false);
      }
    }

    return false;
  }, [updateChannel]);

  const handleOpenSystemUpgradeModal = useCallback(async () => {
    if (!canOpenSystemUpgradeModal) {
      const checked = await handleCheckSystemUpgrade();

      if (!checked) {
        return;
      }
    }
    setSystemUpgradeModalOpen(true);
  }, [canOpenSystemUpgradeModal, handleCheckSystemUpgrade]);

  const handleConfirmSystemUpgrade = useCallback(async () => {
    setSystemUpgradeExecuting(true);
    try {
      const response = await runSystemUpgrade(
        systemUpgradeSelectedVersion || undefined,
        updateChannel,
      );

      if (response.code === 0 && response.data) {
        setSystemUpgradeModalOpen(false);
        setSystemUpgradeSelectedVersion("");
        toast.success("升级已开始，约 1 分钟后刷新页面", { duration: 8000 });
      } else {
        toast.error(response.msg || "面板升级失败");
      }
    } catch {
      toast.error("面板升级失败，请重试");
    } finally {
      setSystemUpgradeExecuting(false);
    }
  }, [systemUpgradeSelectedVersion, updateChannel]);

  return {
    systemUpgradeInfo,
    systemUpgradeLoading,
    systemUpgradeChecking,
    systemUpgradeExecuting,
    systemUpgradeModalOpen,
    setSystemUpgradeModalOpen,
    systemUpgradeReleases,
    systemUpgradeReleasesMatchChannel,
    systemUpgradeSelectedVersion,
    setSystemUpgradeSelectedVersion,
    canTriggerSystemUpgrade,
    canOpenSystemUpgradeModal,
    loadSystemUpgradeInfo,
    handleCheckSystemUpgrade,
    handleOpenSystemUpgradeModal,
    handleConfirmSystemUpgrade,
  };
}
