# PostgreSQL

FLYX-BBLB 默认使用 SQLite，也可以切换到 PostgreSQL。单机个人使用时 SQLite 已足够；只有多实例、集中备份或已有 PostgreSQL 环境时才需要迁移。

## 环境变量

在面板部署目录的 `.env` 中设置：

```dotenv
FLYX_BBLB_DB_TYPE=postgres
FLYX_BBLB_DATABASE_URL=postgres://user:password@postgres:5432/flyx_bblb?sslmode=disable
```

也可以使用安装脚本的 PostgreSQL 迁移菜单，由脚本生成对应配置。旧版本环境变量 `DB_TYPE`、`DATABASE_URL` 仍会在兼容读取时使用。

## 迁移前准备

1. 停止新的转发规则和服务器编辑操作。
2. 在面板中导出 JSON 备份。
3. 记录当前安装目录和 Compose 配置。
4. 确认 PostgreSQL 数据库可连接，且账号有创建表和索引的权限。

## 安装脚本迁移

重新运行 `panel_install.sh`，选择 PostgreSQL 相关菜单。脚本会启动 PostgreSQL 容器、写入连接配置并重启后端。首次启动时 GORM 会自动创建表结构。

## 迁移后检查

- 登录面板，确认服务器、隧道和转发规则数量正确。
- 检查 **设置 → 系统与升级** 中的版本和存储信息。
- 在服务器页确认 Agent 可以正常连接。
- 暂时保留 SQLite 数据目录直到确认迁移成功。

## 回退

如果迁移失败，保留原始 SQLite 数据目录并恢复原来的 `.env`、Compose 配置，再重启面板。不要在没有备份的情况下删除旧数据库。
