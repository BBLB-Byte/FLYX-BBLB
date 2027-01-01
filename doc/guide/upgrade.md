# 升级

## 从上游 FLYX 迁移

FLYX-BBLB 1.0.0 对项目品牌和运营标识做了全量改名，不应把旧版部署当作无感原地升级：

- 面板镜像、容器、数据卷和网络使用新的 `ghcr.io/bblb-byte/flyx-bblb-*` 与 `flyx-bblb-*` 命名，默认部署目录为 `/opt/flyx-bblb-panel`，版本变量为 `FLYX_BBLB_VERSION`。
- 节点 Agent 使用 `flyx-bblb-agent` 服务、`/etc/flyx-bblb-agent` 数据目录和 `ghcr.io/bblb-byte/flyx-bblb-agent` 镜像；Release 二进制为 `flyx-bblb-agent-amd64` 与 `flyx-bblb-agent-arm64`。
- 从旧版迁移前，请先备份面板部署目录中的 `.env`、`docker-compose.yml`、数据库文件以及节点数据目录。
- 如果需要在原服务器上复用旧数据，请先停止旧服务，再显式把旧数据卷或数据库接入新的 `FLYX_BBLB_*` 配置；确认数据完整后再移除旧部署。
- 同一台服务器同时运行旧版和其他面板时，不要共用容器名、数据卷、网络、监听端口或节点数据目录。

## 面板内升级

**设置** → **系统与升级** → **面板自升级** → **检查更新** → **立即升级**。

升级会拉取新镜像并重建前后端容器，约 1 分钟后刷新页面即可。页面没有变化时，通常是浏览器或 CDN 缓存，刷新或清理缓存即可。

## 脚本升级

重新运行安装脚本，选 `2. 更新面板`。脚本会按运行中容器的标签找到部署目录（新安装默认为 `/opt/flyx-bblb-panel`）；找不到时，在部署目录（存放 `docker-compose.yml` 和 `.env` 的目录）里运行：

```bash
curl -L https://github.com/BBLB-Byte/FLYX-BBLB/releases/latest/download/panel_install.sh -o panel_install.sh && chmod +x panel_install.sh && ./panel_install.sh
```

数据会保留，更新前会自动备份到部署目录的 `backups/`。

## 指定版本

到 [Releases](https://github.com/BBLB-Byte/FLYX-BBLB/releases) 选择已发布的版本，复制该版本的面板安装命令。

## agent 升级

**服务器** 页选择服务器 → **升级**，留空版本即使用最新版；点 **多选** 可以批量升级。也可以在服务器上重新运行服务器安装脚本。

面板升级后建议把 agent 也升级到同一版本：新功能（例如回程检测、订阅流量统计）需要新 agent，旧 agent 能照常转发，只是用不了这些功能。内核（Xray / sing-box / Snell）的版本在 **落地 → 内核** 里单独更换，见 [内核与协议](./kernels.md)。

### 流量可靠上报

先升级面板，再升级 agent。新版 agent 将已采集、待确认的转发流量保存在工作目录的 `traffic-*.json` 中，网络失败或重启后继续重试；面板按批次去重，规则流量、共享用量和统计记录一起提交。请保留该目录及文件，容器部署需要保留 agent 数据卷。

旧 agent 仍可向新版面板上报，但不能获得跨重试去重和本地待发送缓冲的保障。新版 agent 连接不支持 `/flow/upload/v2` 的旧面板时会保留待上报数据，升级面板后继续发送。缓冲保护已落盘的采样；进程突然退出前尚未采集或落盘的字节无法补回。

面板游标因旧备份恢复或数据库重建而丢失时，节点会保留当前待确认批次，重新建立上报流并继续发送。完整流量数据备份现在同时保存去重游标；导入旧格式完整备份会清理所恢复节点的旧游标，让节点自动重新建立上报流。部分数据导入不替换游标。已被节点确认并删除、但不在备份中的历史用量不能凭空恢复。

明确被面板拒绝的批次会拆分重试，正常条目继续入账。仍无效的单条记录或批次身份冲突会保存在同目录的 `traffic-*.json.rejected-*.json`，并打印日志；这些记录不自动重新入账，需要检查配置和账目后人工处理。留档或队列保存失败时保留原批次。普通网络错误、代理返回的错误页和无法识别的响应不会触发丢弃。

## 修复面板内升级

面板内升级提示“部署docker-compose.yml不可用”时：3.0.6 及更早版本的面板内升级会把后端容器的部署目录挂载弄丢，之后面板内升级会一直提示这个错误。数据不受影响，修复一次即可：

1. 在服务器上进入存放 `docker-compose.yml` 和 `.env` 的目录（常见为 `/root`，或当初运行安装脚本的目录），用 `ls` 确认这两个文件都在
2. 执行：

   ```bash
   docker compose up -d --force-recreate backend frontend
   ```

也可以在该目录运行 3.0.7 及以后的安装脚本，选“更新面板”，会顺带修复。

## 发布仓库是私有仓库

自己 fork 后把仓库设为私有时，GitHub 不再对外提供 Release 文件和镜像，面板内升级、服务器安装和 agent 升级都会失败。给面板配置一个令牌即可恢复（BBLB-Byte/FLYX-BBLB 是公开的，不需要这一步）：

1. 在 GitHub **Settings** → **Developer settings** → **Personal access tokens (classic)** 新建令牌，勾选 `repo`；面板内升级还要拉取私有镜像，再勾选 `read:packages`。
2. 在面板部署目录的 `.env` 里加一行 `GITHUB_TOKEN=令牌`，然后 `docker compose up -d` 重建后端（旧版 `docker-compose.yml` 需要在 `backend.environment` 里加上 `GITHUB_TOKEN: ${GITHUB_TOKEN:-}`，见 [常见问题](./faq.md)）。令牌只在面板服务器上，不会显示在网页里，也不会进入备份。
3. **设置** → **服务器与监控** 打开 **GitHub 加速**，加速地址选 **面板中转**。服务器从面板下载 agent 和安装脚本，令牌只留在面板上，不会下发到服务器。

之后面板内升级、服务器 **升级** 按钮和面板生成的安装命令都和以前一样使用。用 Docker 方式部署的服务器拉取私有镜像前，需要在服务器上先 `docker login ghcr.io`（用户名是 GitHub 用户名，密码是带 `read:packages` 的令牌）。

::: tip
面板经中转下载私有仓库的文件需要 1.0.0 或更新版本。面板还是旧版本时，先在部署目录手动升级一次：`docker login ghcr.io` 后，把 `.env` 里的 `FLYX_BBLB_VERSION` 改成新版本号，再运行 `docker compose pull && docker compose up -d`。
:::

::: warning
面板中转对能访问面板地址的人开放，配置令牌后，私有仓库的 Release 文件（agent、安装脚本、compose 文件）也能经面板中转下载，源码不会。
:::

