# huabu 本地变更日志（二开）

> 每次发版追加：tag、commit、改动、验证结果、回滚方式。
> 规则见项目根目录的 `AGENTS.md`（本仓库外，仅本机）。

## v1.9.4-local.20261230-1（升级：合并上游 v1.9.3 / v1.9.4）

- **基准**：上游 `ddcat-ai/open-ai-canvas` tag `v1.9.4` = `d331eca9e96c9652cefa8d1f2a908f5180bae90e`（2026-12-29）。
- **上游变更**：从 12-11 基线合并 v1.9.3、v1.9.4（117 个上游提交）；主数据库 schema 126 → 134（v1.9.3 把主迁移 121→133、独立迁移 5→7；v1.9.4 133→134 新增 `user_appearances`）。许可证由 MIT 改为 MITNC-1.1（用户已确认接受）。
- **保留的二开**：
  - 电商多图 ZIP 导出修复（同源 GET iframe）：`web/src/pages/ecommerce/export.ts`；同步更新 `web/test/ecommerce-native-download.test.ts` 为断言同源 GET iframe 导航、顺序与慢响应回收（原测试仍断言旧 POST 表单，升级验证时失效）。
  - H3 视频插件 `huabu-h3-video` 1.2.0（FL2VA + Pika Flex 6 步；`feature/huabu-h3-video` 合入 dev）；README 修正为 FL2VA 现用、Ref2VA 已从 GPU 移除。
  - 自建发布工作流 `huabu-release.yml`（backend+web 同 tag，linux/amd64）；`.gitignore` 合并上游 yingce-bridge 段与本地敏感文件段。
  - 继续不启用官方 Host Updater / 在线更新（用户确认）。
- **验证（本地推送前）**：`bun scripts/verify-before-push.mjs`（Bun 1.3.9，干净工作区）共 13 项、0 失败：web typecheck/lint/format/test（4191 项测试）与 backend gofmt/pi-runtime/list-app/internal/app 四分片及其余包单测全部通过。未覆盖：web:e2e（无预演台改动）、golangci-lint（本机未装，Agent 架构测试含在 backend:test-rest）、依赖 PostgreSQL/Redis 的 5 个后端用例（本机缺服务会跳过，由 CI 兜底）、Payment 插件双架构制品（由 CI 检查）。首次用 Bun 1.5.0 时 2 个时序类测试误报，切回项目锁定的 1.3.9 后通过。
- **验证（构建）**：GitHub Actions run `52706125373`（huabu-release，tag `v1.9.4-local.20261230-1`）成功（约 4m32s）；Docker Hub 已推送 `miaochi/huabu-backend:v1.9.4-local.20261230-1` 与 `miaochi/huabu-web:v1.9.4-local.20261230-1`（linux/amd64）。
- **验证（测试机）**：先手动备份 `/srv/backup/huabu/2026-12-30_155353`（pg_dump 49M 可读、tgz 校验通过）→ 停旧 web/backend → `migrate` up（schema 126 → 134，独立迁移 5 → 7）→ verify 退出码 0 → `up -d`。`/api/health/ready` 返回 ready（version `v1.9.4-local.20261230-1`、commit `0315c6b9`、schema 134/134、yingce 7/7）；公网 https://yingce.bonnei.com 首页 200；插件 133→142，H3 插件/工作流 `fasth3_0921` 仍在 catalog；渠道 4 个仍全部启用（含自建 H3 GPU）；电商项目 3 个、任务 358 条保留；GET 多图导出 3 张 → 200 application/zip、3 个 PNG 且 CRC 通过；内嵌 Agent 健康（mode=embedded、healthy=true）；后台系统更新页仍 supported=false（未启用官方在线更新）；backend 日志无报错；升级后备份 `/srv/backup/huabu/2026-12-30_155653` 成功。临时验证会话已删除。未发起新的模型生成（避免产生费用），既有任务/资源与导出链路已实测。
- **验证（生产机）**：先手动备份 `/srv/backup/huabu/2026-12-30_155728`（pg_dump 8.9M、pg_restore 列出 1322 项、tgz 校验通过）→ 停旧 web/backend → `migrate` up + verify 退出码 0 → `up -d`。health ready（同 tag/commit、schema 134/134、yingce 7/7）；公网 https://huabu.bonnei.com 首页 200；渠道 3 个仍全部启用、电商项目 1 个、任务 15 条保留；GET 多图导出 10 张 → 200 application/zip、10 个 PNG 且 CRC 通过；内嵌 Agent 健康；系统更新页仍 supported=false；backend 日志无报错；升级后备份 `/srv/backup/huabu/2026-12-30_155914` 成功。临时验证会话已删除。注意：H3 插件随本次镜像进入生产内置插件（source=official），生产未新增 H3 渠道，普通用户 catalog 不含 H3，仅管理员系统渠道协议可选；生产插件数 132→142（含上游新增内置插件与 H3）。
- **回滚**：镜像回退到旧 tag：测试机 `v1.9.2-local.20261215-1`、生产机 `v1.9.2-local.20261214-1`（两机本地均保留旧镜像；把 `.env.bak.pre-v1.9.4-*` 的 `HUABU_*_IMAGE` 改回旧 tag 后 `docker compose up -d` 即可仅回滚镜像）。由于数据库已迁移到 schema 134（旧版不识别），完整回滚还需停 backend/web，用各自升级前备份恢复 PostgreSQL（`huabu-postgres.dump`）与 `/srv/huabu/data`（`huabu-data.tgz`，含插件包与 `.settings-key`）后再以旧 tag 启动；恢复演练另行安排。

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
