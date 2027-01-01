# 安装面板

面板使用 Docker 部署，建议安装在一台长期在线的 Linux 服务器上。Agent 安装见 [安装 Agent](./agent.md)。

## 环境要求

- Linux（推荐 Debian 10+ / Ubuntu 20.04+）
- Docker 与 Docker Compose
- root 权限
- 面板前端和后端端口可被你的管理设备和 Agent 访问

还没有 Docker 时，可以先按 Docker 官方方式安装；面板安装脚本会自行拉起所需容器。

## 一键安装

```bash
curl -L https://github.com/BBLB-Byte/FLYX-BBLB/releases/latest/download/panel_install.sh -o panel_install.sh \
  && chmod +x panel_install.sh \
  && ./panel_install.sh
```

脚本会询问前端端口和后端端口，默认分别为 `6366` 和 `6365`。如果端口已被占用，脚本会给出可用端口建议。

默认部署目录是 `/opt/flyx-bblb-panel`，也可以通过环境变量指定：

```bash
PANEL_DEPLOY_DIR=/opt/my-panel ./panel_install.sh
```

脚本会自动检测 IPv6 支持情况，并在需要时配置 Docker IPv6 网络。

## 登录面板

安装完成后打开：

```text
http://<面板服务器IP>:6366
```

默认管理员账号：

- 用户名：`admin_user`
- 密码：`admin_user`

首次登录系统会要求修改账号和密码。请不要在公网环境中继续使用默认凭据。

## 维护菜单

再次执行 `panel_install.sh` 会进入维护菜单，常见操作包括：

1. 安装或更新面板
2. 更新现有面板
3. 卸载面板
4. 迁移到 PostgreSQL
5. 配置或关闭 HTTPS
6. 退出

升级面板前建议先在面板中导出一份 JSON 备份。

## 配置 HTTPS

安装结束时可以选择配置域名 HTTPS，也可以在维护菜单中选择 **配置 / 管理 HTTPS**：

- **自动申请证书**：填写已解析到本机的域名，脚本使用 Caddy 自动申请和续期证书，并生成 Compose 覆盖配置。
- **自定义证书**：填写证书链和私钥路径，可指定监听地址和端口。
- **关闭 HTTPS**：删除覆盖配置并恢复 HTTP 访问。

配置 HTTPS 后，如果使用通行证密钥登录，请确认环境变量 `FLYX_BBLB_WEBAUTHN_ORIGIN` 与实际访问地址一致。

手动配置反向代理时，把外部 HTTPS 流量反代到面板前端端口（默认 `6366`）即可。隧道诊断流和实时状态使用 WebSocket / SSE，代理需要允许长连接。

## 安装后的第一步

1. 修改管理员密码。
2. 进入 **设置 → 基本**，填写 Agent 能访问的“面板后端地址”。
3. 进入 **服务器** 添加服务器并安装 Agent。

下一步：[安装 Agent](./agent.md)。
