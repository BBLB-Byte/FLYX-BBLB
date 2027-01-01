# 安装 Agent

Agent 需要安装在参与转发的 Linux 服务器上。它连接面板、执行隧道和转发配置，并上报服务器状态和地址信息。

## 准备

- Linux amd64 / arm64，root 权限
- 已安装 Docker（推荐）或使用脚本支持的系统服务模式
- 面板 **设置 → 基本** 中可以访问的“面板后端地址”
- 目标服务器能访问面板后端端口

## 在面板中获取安装命令

1. 打开 **服务器 → 新建服务器**。
2. 只需要填写名称；IPv4、IPv6、域名可留空。
3. 选择转发方式：
   - `agent`：安装 Agent，由面板实时下发配置。
   - `nftables`：由面板通过 SSH 下发 nftables 规则，不使用 Agent 进程。
4. 保存后打开服务器的 **安装命令**，复制适合目标服务器的命令。

安装命令会自动填入面板后端地址和该服务器唯一的密钥。不要把安装命令发给不可信的人。

## Agent 自动探测

Agent 首次连接后会上报：

- 系统主机名和域名（系统主机名为完整域名时）
- 网卡 IPv4 / IPv6 地址
- Agent 与面板连接的来源地址
- Agent 通过公共 IP 探测服务得到的公网 IPv4 / IPv6（可用环境变量关闭）

面板只把这些探测结果写入空字段：

- 手动填写的 IPv4、IPv6、域名不会被覆盖。
- 已有地址不会因为 Agent 后续网络变化而被自动改写；需要修改时请在服务器编辑窗口手动更新。

如果不希望 Agent 访问公共 IP 探测服务，可以在安装前设置：

```bash
FLYX_BBLB_AGENT_PUBLIC_IP_PROBE=0
```

也可以使用旧名称 `FLVX_AGENT_PUBLIC_IP_PROBE=0`。关闭后面板仍会从 Agent WebSocket 来源地址和本机网卡获取可用地址。

## 手动安装

如果不想使用面板生成的安装命令，可以直接运行安装脚本：

```bash
curl -L https://github.com/BBLB-Byte/FLYX-BBLB/releases/latest/download/install.sh -o install.sh \
  && chmod +x install.sh \
  && ./install.sh
```

脚本会询问面板地址和服务器密钥，然后安装并启动 `flyx-bblb-agent` 服务。

## 升级和回退

- Agent 在线时可以在服务器页直接升级或回退。
- 离线服务器会在重新上线后收到待执行的升级任务。
- 也可以在服务器上重新运行安装脚本或使用面板“安装命令”中的 Docker / Compose 方式重新部署。

## 删除服务器

删除服务器时可以选择同时卸载服务器上的 Agent。卸载会停止并删除 Agent、nftables 规则和调优配置；如果只是把服务器迁移到另一个面板，请取消勾选。
