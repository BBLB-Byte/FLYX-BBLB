# 通行证密钥登录

通行证密钥（Passkey / WebAuthn）可以让管理员使用系统指纹、面容或安全密钥登录，减少对密码的依赖。

## 启用条件

- 面板需要通过 HTTPS 或 localhost 访问。
- 后端环境变量 `FLYX_BBLB_WEBAUTHN_ORIGIN` 需要设置为实际访问地址，例如 `https://panel.example.com`。
- 浏览器支持 WebAuthn。

安装脚本配置 HTTPS 时通常会自动处理 origin。手动部署时请在 `.env` 中补充：

```dotenv
FLYX_BBLB_WEBAUTHN_ORIGIN=https://panel.example.com
```

## 绑定密钥

1. 使用管理员密码登录。
2. 进入 **账户与登录 → 通行证密钥**。
3. 输入当前密码，按照浏览器提示创建钥匙。
4. 保存后登录页会出现“使用通行证密钥登录”。

## 安全建议

- 至少保留一种可用的找回方式，例如密码登录或 GitHub 登录。
- 更换域名或反向代理地址后，需要重新核对 WebAuthn origin。
- 不要把通行证密钥和密码同时交给他人。
