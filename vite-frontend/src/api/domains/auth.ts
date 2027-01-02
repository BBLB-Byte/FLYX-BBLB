import type { UpdatePasswordPayload } from "../types";

import Network from "../network";

// 登陆相关接口
export interface LoginData {
  username: string;
  password: string;
  captchaId: string;
}

export interface LoginResponse {
  token: string;
  role_id: number;
  name: string;
  requirePasswordChange?: boolean;
}

export const login = (data: LoginData) =>
  Network.post<LoginResponse>("/user/login", data);

export interface PasskeyOptions {
  sessionId: string;
  options: { publicKey: Record<string, unknown> };
}

export interface PasskeyItem {
  id: string;
  name: string;
  createdAt: number;
  lastUsedAt: number;
}

export const getPasskeyStatus = () =>
  Network.post<{ enabled: boolean }>("/user/passkey/status");
export const beginPasskeyLogin = () =>
  Network.post<PasskeyOptions>("/user/passkey/login/begin", {});
export const finishPasskeyLogin = (sessionId: string, credential: unknown) =>
  Network.post<LoginResponse>("/user/passkey/login/finish", {
    sessionId,
    credential,
  });
export const beginPasskeyRegistration = (password: string) =>
  Network.post<PasskeyOptions>("/user/passkey/register/begin", { password });
export const finishPasskeyRegistration = (
  sessionId: string,
  credential: unknown,
  name: string,
) =>
  Network.post("/user/passkey/register/finish", {
    sessionId,
    credential,
    name,
  });
export const listPasskeys = () =>
  Network.post<PasskeyItem[]>("/user/passkey/list");
export const deletePasskey = (id: string, password: string) =>
  Network.post("/user/passkey/delete", { id, password });

export interface GithubInfo {
  enabled: boolean;
  bound: boolean;
  login?: string;
  createdAt?: number;
}

/** Which ways in the login page offers; no login needed. */
export const getLoginMethods = () =>
  Network.post<{
    password: boolean;
    userPassword?: boolean;
    github: boolean;
    passkey: boolean;
  }>("/user/login/methods");
export const getGithubStatus = () =>
  Network.post<{ enabled: boolean }>("/user/github/status");
export const beginGithubLogin = (redirectUri: string) =>
  Network.post<{ url: string }>("/user/github/login/begin", { redirectUri });
export const finishGithubLogin = (code: string, state: string) =>
  Network.post<LoginResponse>("/user/github/login/finish", { code, state });
export const getGithubInfo = () =>
  Network.post<GithubInfo>("/user/github/info");
export const beginGithubBind = (redirectUri: string, password: string) =>
  Network.post<{ url: string }>("/user/github/bind/begin", {
    redirectUri,
    password,
  });
export const finishGithubBind = (code: string, state: string) =>
  Network.post<{ login: string }>("/user/github/bind/finish", { code, state });
export const unbindGithub = (password: string) =>
  Network.post("/user/github/unbind", { password });

// 修改密码接口
export const updatePassword = (data: UpdatePasswordPayload) =>
  Network.post("/user/updatePassword", data);

// 验证码状态
export const checkCaptcha = () => Network.post("/captcha/check");
