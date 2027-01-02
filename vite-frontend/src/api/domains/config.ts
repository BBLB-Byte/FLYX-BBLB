import type {
  BackupImportPayload,
  BackupImportResult,
  StorageSummaryApiData,
  SystemUpgradeCheckApiData,
  SystemUpgradeRunApiData,
  SystemUpgradeVersionApiData,
} from "../types";
import type { ReleaseChannel } from "./common";

import axios from "axios";

import Network from "../network";

// 网站配置相关接口
export const getConfigs = () =>
  Network.post<Record<string, string>>("/config/list");
export const getConfigByName = (name: string) =>
  Network.post<{ name: string; value: string }>("/config/get", { name });
export const getPublicConfigByName = (name: string) =>
  Network.post<{ name: string; value: string }>("/public/config/get", { name });
export const updateConfigs = (configMap: Record<string, string>) =>
  Network.post("/config/update", configMap);
export const updateConfig = (name: string, value: string) =>
  Network.post("/config/update-single", { name, value });

export const getStorageSummary = () =>
  Network.get<StorageSummaryApiData>("/system/storage");

/** One periodic background job's latest outcome (see job_status.go). */
export interface JobStatusApiItem {
  name: string;
  lastRunTime: number;
  lastSuccessTime: number;
  lastDurationMs: number;
  consecutiveFailures: number;
  lastError: string;
  updatedTime: number;
}

export const getJobStatuses = () =>
  Network.post<{ items: JobStatusApiItem[]; total: number }>(
    "/system/job-status/list",
  );

export const getSystemUpgradeVersion = () =>
  Network.post<SystemUpgradeVersionApiData>("/system/version");

export const checkSystemUpgrade = (channel: ReleaseChannel = "stable") =>
  Network.post<SystemUpgradeCheckApiData>("/system/check-updates", {
    channel,
  });

export const runSystemUpgrade = (
  version?: string,
  channel: ReleaseChannel = "stable",
) =>
  Network.post<SystemUpgradeRunApiData>(
    "/system/upgrade",
    { version: version || "", channel },
    { timeout: 60 * 1000 },
  );

/** Backups uploaded to a private GitHub Gist (see gist_backup.go). */
export interface GistBackupStatus {
  configured: boolean;
  /** The saved token's start and end, e.g. "ghp_••••••••a1b2". */
  tokenHint: string;
  encrypted: boolean;
  /** 0 = automatic upload off. */
  intervalHours: number;
  gistUrl: string;
  /** Last attempt and last upload that made a revision (unix ms). */
  lastAt: number;
  lastUpload: number;
  lastError: string;
}
export interface GistBackupVersion {
  version: string;
  committedAt: number;
}
export const getGistBackupStatus = () =>
  Network.post<GistBackupStatus>("/backup/gist/status");
/** An empty token or password keeps the saved one. */
export const saveGistBackup = (data: {
  token?: string;
  clearToken?: boolean;
  password?: string;
  clearPassword?: boolean;
  intervalHours: number;
}) => Network.post<GistBackupStatus>("/backup/gist/save", data);
export const uploadGistBackup = () =>
  Network.post<{
    result: { uploaded: boolean; message: string };
    status: GistBackupStatus;
  }>("/backup/gist/upload", {}, { timeout: 120000 });
export const getGistBackupVersions = () =>
  Network.post<GistBackupVersion[]>("/backup/gist/versions");
export const restoreGistBackup = (data: {
  version: string;
  password: string;
}) => Network.post("/backup/gist/restore", data, { timeout: 120000 });

export const exportBackup = async (types: string[] = []) => {
  const token = window.localStorage.getItem("token") || "";
  const baseURL = (axios.defaults.baseURL || "/api/v1/").replace(/\/+$/, "");

  const response = await axios.post(
    `${baseURL}/backup/export`,
    { types },
    {
      headers: {
        Authorization: token,
        "Content-Type": "application/json",
      },
      responseType: "blob",
    },
  );

  const url = window.URL.createObjectURL(new Blob([response.data]));
  const link = document.createElement("a");

  link.href = url;
  const timestamp = new Date().toISOString().slice(0, 19).replace(/[:-]/g, "");

  link.setAttribute("download", `backup_${timestamp}.json`);
  document.body.appendChild(link);
  link.click();
  document.body.removeChild(link);
  window.setTimeout(() => window.URL.revokeObjectURL(url), 1000);
};

export const importBackup = (data: BackupImportPayload) =>
  Network.post<BackupImportResult>("/backup/import", data);
