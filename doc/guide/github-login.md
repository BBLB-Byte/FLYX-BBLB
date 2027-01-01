# GitHub 登录

GitHub 登录是可选的个人管理员登录方式。启用后，管理员可以绑定自己的 GitHub 账号，并用 GitHub 快速登录面板。

## 配置 OAuth App

在 GitHub 的 **Settings → Developer settings → OAuth Apps** 新建 OAuth App：

- Homepage URL：你的面板访问地址
- Authorization callback URL：`https://你的面板地址/github-callback`

然后在面板 **设置 → 安全与登录**：

1. 打开“启用 GitHub 登录”。
2. 填写 Client ID 和 Client Secret。
3. 保存后进入 **账户与登录 → GitHub 登录** 完成绑定。

只有已经绑定到管理员账号的 GitHub 账号可以登录。未绑定的 GitHub 账号不会被自动注册，也不会获得面板访问权限。

## 禁止密码登录

绑定 GitHub 后，可以在设置中打开“禁止密码登录”。开启前请确认：

- GitHub OAuth 配置有效。
- 管理员已成功绑定 GitHub。
- 你仍保留通行证密钥或服务器端恢复方式。

如果被锁在外面，可以在面板服务器上通过后端命令恢复密码登录入口，具体命令以当前版本的设置页提示为准。
