# huabu 本地变更日志（二开）

> 每次发版追加：tag、commit、改动、验证结果、回滚方式。
> 规则见项目根目录的 `AGENTS.md`（本仓库外，仅本机）。

## v1.9.2-local.20261214-1（首次自建镜像，基线 = 上游 main）

- **基准**：上游 `ddcat-ai/open-ai-canvas` main = `1d30d601eecaa2645fd9bdd430836d72417353e6`（2026-12-11）。
- **功能改动**：无（与上游一致，首次只跑通自建镜像链路）。
- **本仓库新增/调整**：
  - `.github/workflows/huabu-release.yml`：push tag `v*-local.*` 或手动触发 → 构建 `linux/amd64` 的 backend（`backend/Dockerfile`）与 web（`Dockerfile`）→ 推送 Docker Hub `miaochi/huabu-backend:<tag>`、`miaochi/huabu-web:<tag>`（同一 tag）。
  - `.gitignore` / `.dockerignore` 增补敏感文件排除（证书、密钥、备份等）。
  - 本文件 `CHANGELOG.local.md`。
- **验证（构建）**：GitHub Actions run `49278725137` 成功（`success`，2026-12-14T11:45:27Z → 11:50:00Z）；Docker Hub 已推送两个 `linux/amd64` 镜像：
  - `docker.io/miaochi/huabu-backend:v1.9.2-local.20261214-1`（digest `sha256:62fb1a9f41b430e99de6ed78c8b25b9364535af28573e1feb350b5318920f0c0`，约 210MB）
  - `docker.io/miaochi/huabu-web:v1.9.2-local.20261214-1`（digest `sha256:98c6955854b3adce6e0fd1f7ef910eebd959677966238da85e55ba04bdfe09f7`，约 148MB，压缩 141.17MB）
- **验证（部署）**：待测试机（192.168.2.6）拉取该 tag 验证真实首页/注册/模型/生图/视频/资产/备份后回填。
- **回滚**：首次上线，无旧本地 tag；如需回退，后续用上一个成功 tag。

## v1.9.2-local.20261215-1（修复：电商 Agent 多图 ZIP 导出 403）

- **改动**：`web/src/pages/ecommerce/export.ts` —— 多张图片导出由隐藏 iframe 表单 POST 改为**同源 GET**（`/api/ecommerce/download?resourceId=...&resourceId=...`，iframe 导航）。后端 `ecommerce/download` 本来就同时支持 GET/POST（`c.QueryArray("resourceId")` / `c.PostFormArray`），本次只改前端发起方式。
- **根因**：多图导出时隐藏表单 POST 的请求头为 `origin: null`；后端 `cmd/server/main.go` 的 `cors()` 只接受配置域名来源（同源按 Host 比对），`null` 无法归一化 → 403「不允许的跨域来源」，前端提示「图片导出未完成：不允许的跨域来源。可以重新点击导出。」
- **验证依据**：浏览器 `page.evaluate` 直接 `fetch('/api/ecommerce/download?resourceId=...×3', {credentials:'include'})` 返回 **200、content-type application/zip、attachment**（带 Cookie 正常）；仅表单 POST 失败。
- **验证（构建）**：GitHub Actions run `49453569996` 成功（tag `v1.9.2-local.20261215-1`），Docker Hub 已推送 `miaochi/huabu-backend` 与 `miaochi/huabu-web` 同 tag（linux/amd64）。**部署验证待做**：升级测试机后，在项目页点「导出全部 10 张」→ 应下载「电商图片.zip」；生产同。
- **回滚**：回退到上一个 tag `v1.9.2-local.20261214-1` 的镜像。
