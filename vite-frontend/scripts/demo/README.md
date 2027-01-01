# 在线演示

在线演示（`VITE_DEMO=true` 构建，随文档发布在 `/FLYX-BBLB/demo/`）没有后端：`src/demo/index.ts` 在浏览器里用 `src/demo/fixtures.json` 回答接口。演示只保留 FLYX-BBLB 私人纯转发版的服务器、隧道、转发规则和设置页面，并以唯一管理员身份登录。

`fixtures.json` 是从示例面板录制的兼容快照。已移除的节点、入站、订阅、用户、内核和共享接口不会出现在页面里；无需为这些旧数据重新录制。修改当前页面使用到的接口时，请同步更新 `src/demo/index.ts` 与 `src/demo/fixtures.json`。

## CI 检查

CI 会打包演示站，用无头 Chrome 走一遍当前管理员页面。页面报错、被弹回登录页，或者请求了没录到的接口（控制台里的 `[demo] not recorded: …`）都会让 CI 失败。本地运行：

```bash
VITE_DEMO=true VITE_BASE=/FLYX-BBLB/demo/ pnpm exec vite build --outDir dist-demo --emptyOutDir
node scripts/demo/check.mjs dist-demo   # CHROME=/path/to/chrome 可指定浏览器
```

新页面需要加入 `scripts/demo/check.mjs` 的 `ADMIN_PAGES` 列表；新增接口需要补充演示数据，否则检查会报出缺失路径。
