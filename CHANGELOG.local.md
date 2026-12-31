# huabu 本地变更日志（二开）

> 每次发版追加：tag、commit、改动、验证结果、回滚方式。
> 规则见项目根目录的 `AGENTS.md`（本仓库外，仅本机）。

## v1.9.4-local.20270101-1（功能：妆造参考接入 + 统一「画面参考」抽屉第四页签「妆造」+ 短剧角色造型外观入口）

- **基准**：`feature/wardrobe-reference`（`efb13cda`，基于 `80c330cc`，2026-12-31 深夜～2027-01-01 凌晨）合入 `dev`；只改前端 + 宿主静态站 + 技能包，**后端/迁移/计费/模型未动**。原计划命名 `20261231-5`，跨零点以实际发布日命名。
- **需求与拍板（老板 2026-12-31 确认）**：妆造间有集成价值；P0 实施；DLC v1 排除；单品描述中的展示方式词不自动改写、预览可编辑；写入默认中文、英文可选。随后确认上线并继续 P1 两项。
- **功能改动（P0）**：
  - 新增 `web/src/components/composition/prompt-wardrobe.ts` + `web/test/prompt-wardrobe.test.ts`：「妆造要求：」多行块写入/整块替换/移除/提取（块从标题行到下一个「…要求：」段标题或文末；重复段只留第一段；半角冒号兼容；空文本忽略；不写 lookId）；与构图/表情/画风段并存互不覆盖。另导出 `LOOK_NAME_MAX_LENGTH=60`、`suggestLookName()`：造型名为空时带入妆造名并截断，已填写的名字不覆盖。
  - `web/src/components/reference/ReferencePickerDialog.tsx`：`ReferenceKind` 加 `wardrobe`；页签「妆造」第 4 位；`VITE_WARDROBE_BASE || /wardrobe/`；处理 `wardrobe:apply`（只接受 `kind:"setting"`，B 模式 `portrait` 不写入）；`variant="appearance"` 时直接写纯造型设定（无前缀），其余入口 `applyWardrobeToPrompt`；撤销 toast 支持妆造；appearance 抽屉提示文案区分。
  - `web/src/components/canvas/canvas-cloud-agent-composer.tsx`：Agent 输入框增加「妆造参考：{造型名} ×」chip（仅提示词仍含对应块时显示，可单独移除）。
  - 短剧入口：`cast-looks.tsx` 新建/编辑造型表单外观下「妆造间 · 挑一套造型」；`panels.tsx` 角色本体「外貌描述」与造型「造型外观」旁「妆造间」；`cast-create-dialog.tsx` 新建 character 时「外观与设定描述」旁「妆造间」。三处共用抽屉 `initialKind="wardrobe" variant="appearance"`，选完直接写外观字段；仅 LookForm 传 `onApplied` 做造型名联动（造型名空时带入妆造名）。`drama.css` 小样式。
  - 静态站「妆造助手」（`docs/妆造间集成调研-20261231/wardrobe-assistant/` → 宿主 `/srv/huabu/wardrobe/`，**不进镜像/公开仓库**）：只含本体 132 主题/1584 单品/336 套/48 妆发；运行产物 3,326,426 B / 1588 文件（data 597,915 B + 1584 缩略图 2,622,954 B + 前端源码）；A 模式「造型设定」逐字拼单品 prompt + 妆发 hair/makeup（中 106–213 字；英文 411–870 字符；无影棚/画幅/尾句）；B 模式「定妆照提示词」完整复刻原 `buildPrompt()` 三画幅×中英（全量 336×3×2=2016/2016 逐字一致；与 8804 原站默认 character 中 293 字、英 1052 字符等一致）；搜索/性别/场景/时代/地域/主题筛选、24/页、卡片缩略拼板、详情可编辑预览、复制、embed=1 + target=prompt|agent|appearance + lang；嵌入只把 `kind:"setting"` 的 `wardrobe:apply`（type/kind/text/lookId/name/themeName/beautyName/lang 8 字段）交给父页，B 模式只复制不发送。
- **功能改动（P1）**：
  - P1-1 我的配方导入（静态站 `app.js`/`index.html`/`style.css`，资源版本 `?v=20261231-2`）：支持 8804 原页面导出的 `miorning-wardrobe/1` 单个配方 JSON、对象数组、`{recipes:[...]}`；校验 schema、本体单品与槽位、top 必需、原 validRecipe 连体规则（34 件 covers 上装 + 13 件 compatibleWithFullBody）、beauty（缺省按性别兜底 女 b04/男 b02/通用 b01）；`dlc-` 前缀整条跳过、weapon 不支持；转运行时虚拟 look（`my-`+FNV-1a 8 位 hash，name 取 customName→name→我的搭配 ≤80 字，性别/主题/场景/时代/地域推断，与本体完全相同计已存在）；localStorage 键 `wardrobe-assistant.imported.v1`（读/写失败内存降级提示）；「导入我的搭配」「我的配方 N」、结果条 成功/已存在/跳过+原因（最多 3 类）、卡片徽标、详情来源 + 两步确认删除、无导入空态、清空筛选不删导入；A/B 复用同一算法。
  - P1-2 造型名联动：见上（LookForm `onApplied`）。
  - 新包：`docs/妆造间集成调研-20261231/妆造参考技能包.zip`（135,480 B，18 个 md，解压 504,189 B）：`SKILL.md`（name `wardrobe-reference`）+ `references/index.md` + 15 个场景分片（古典幻想 56…科幻机能 8）+ `references/妆发备选.md`（48 条；自动跟随的 24 条 v2b + 旧版 24 条仅手选）；336 套各出现 1 次、中文/EN 设定 336/336 逐字全等、1967 处单品槽位全中、lookId 只在分片出现、无 DLC/图片/IP/URL/密钥；规则：按性别/场景/时代选 1 套、appearance 只写服装+发型+妆容主体、提示词写「妆造要求：」块、一次 1 套、不传单品图、用户已有要求不覆盖、历史/地域注明非考据复原、B 模式仅在用户明确要求时取用；可重建脚本 `build_wardrobe_skill.py`。
- **本地验证（推送前）**：
  - 专项：`bun test test/prompt-wardrobe.test.ts test/prompt-style.test.ts test/prompt-expression.test.ts test/prompt-composition.test.ts`：P0 时 37 pass/0 fail；P1-2 后 `prompt-wardrobe.test.ts` 12 pass/0 fail。
  - 全量：`bun run test` **4228 pass / 0 fail**（647 文件、102472 expect、186.28s，P1-2 改动前；P1-2 仅加 helper 与 3 个用例，由推送前验证复跑全量）。
  - `bun run typecheck` exit 0；改动文件 eslint 0 错、Prettier 通过；`bun run build` exit 0（`dist/assets/ReferencePickerDialog-C5v-O2Ip.js` 含 `wardrobe:apply` 与 `妆造要求`）。
  - 静态站：`node verify_data.cjs` 33 项全过（1584 缩略图、1967 引用）；`build_data.cjs` 可重复；子代理 Playwright 走查（筛选/搜索/分页、A 全量 672 条无外壳、B 2016/2016 逐字对照、复制===文本、键盘/弹层/响应式/404 错误态/导入去重/DLC 跳过/持久化/删除、控制台 0 error、外部请求 0）；集成方在 8814 复核 `?embed=1&target=appearance`：336 套、详情主按钮「用这套妆造」、A 可编辑。
- **推送前验证**：`bun scripts/verify-before-push.mjs`（Bun 1.3.9，`dev` 干净工作区，提交 `d52ebbbb`）**13 项、0 失败**（191.9s，并行 10）；本地未覆盖：`web:e2e`（无预演台改动）、Payment plugin 双架构、Agent golangci-lint v2.5.0（本机未装；Agent 架构测试已含在 backend:test-rest）、依赖 PostgreSQL/Redis 的 5 个后端用例（由 CI 兜底）。
- **GitHub / Docker Hub**：推送 `dev`（`80c330cc..d52ebbbb`，2 个提交：`efb13cda` 功能 + `d52ebbbb` 变更日志）与 lightweight tag **`v1.9.4-local.20270101-1`**（指向 `d52ebbbb6b38fa116e2f43bdb49596d745833b2c`）；`huabu-release` run **52996381067 success**（release job success）。Docker Hub 同 tag linux/amd64：
  - `miaochi/huabu-web:v1.9.4-local.20270101-1` index digest `sha256:03e25ff290f48fa37ed32fc2dc1b216bcac352655efc43875361733999037eb0`（amd64 `sha256:58e840ee480f33952ddc75f77feb10373fdfa80b422c48886fee5e1cb67047c5`）；
  - `miaochi/huabu-backend:v1.9.4-local.20270101-1` index digest `sha256:d69a9cc40e8c61ed4177bdeea7c9ef67006462306bcc78870f986c4fbbd4d3ad`（amd64 `sha256:af614fcb7be6ded264e3fb1d7d92ce9e4d30e917c8217aca8a75997dd3700da7`；本次后端未改，两机仍运行 20261230-1）。
- **测试站部署与实测（2027-01-01 凌晨）**：
  - 静态站：`COPYFILE_DISABLE=1 tar -czhf - index.html style.css app.js data assets | ssh 192.168.2.6` 解压到 `/srv/huabu/wardrobe/`（**1588 个文件**；`du` 7.0M 盘占用，字节 3,326,426）；Nginx 备份 `/etc/nginx/sites-available/yingce-origin.conf.bak.pre-wardrobe-20270101` 后插入 `location = /wardrobe` 301 + `location ^~ /wardrobe/`（root /srv/huabu、no-cache、try_files）；`nginx -t` 通过并 reload；公网 `https://yingce.bonnei.com/wardrobe` 301 → `/wardrobe/` 200（12698b）、`/wardrobe/data/wardrobe.json` 200（597,915b）、`/wardrobe/assets/thumbs/t61-07.webp` 200 image/webp、`app.js` 含 `miorning-wardrobe/1` 2 处。
  - 技能：`妆造参考技能包.zip`（135,480 B、18 个文件、解压 504,189 B）经 `/api/skills/install`（测试站临时管理员会话，用后即删）安装成功：skillId **`fd84b246c685122f85645980efde62a3`**，名称「妆造参考 · 336 套角色造型」、tag `creative`、status=1、source=1、is_private=f、file_count=18、total_bytes=504,189、version_label=1；`auth_sessions` 4→4。
  - web 镜像：测试机 `.env` 备份 `.env.bak.pre-wardrobe-20270101` 后仅改 `HUABU_WEB_IMAGE=docker.io/miaochi/huabu-web:v1.9.4-local.20270101-1`；`docker compose -f docker-compose.server.yml pull web && up -d web`；容器镜像 `sha256:c08ddf1f242c6eb218025cf74dc0b66cbafff6a6b7ec41055e31db4b1109600d`、RepoDigest `miaochi/huabu-web@sha256:03e25ff2…`，web **healthy**；资产 `ReferencePickerDialog-pjAst2Ce.js` 含 `wardrobe:apply`；backend 仍 `v1.9.4-local.20261230-1`（healthy，未动）。
  - **测试站 E2E 实测（独立无头 Chrome，临时管理员会话，2027-01-01 00:08–00:13）**：
    - 图片工作台 `/toolbox/image`：输入原提示词 →「参考」→ 抽屉 4 个页签 `构图/表情/画风/妆造`；切「妆造」→ iframe `https://yingce.bonnei.com/wardrobe/?embed=1&target=prompt&lang=zh`，显示 336 套、首屏 24 卡；搜索「黑色晚宴」→ 3 套；详情主按钮「加入妆造要求」→ 点击后抽屉关闭、toast「已加入妆造：黑色晚宴 · 男士」；原提示词逐字保留（`startsWith` 真），总长 185 = 原 27 字 + 2 个换行 + 「妆造要求：」5 字 + 151 字设定；只 1 个「妆造要求：」块；点 toast「撤销」→ 提示词恢复为原 27 字；再次打开（沿用上次页签=妆造）选另一套（搜索「职业」）应用 → 仍只有 1 个「妆造要求：」块（旧块被整段替换），无串段；全程 0 pageerror / 0 console error。
    - 短剧角色造型：新建临时草稿剧 `163d248c89da68b080e9adb9eb63010d`（名称「妆造E2E临时剧-0101」，不启动制作、不调模型）与临时角色「林晚」→ `/projects/:id`「资产」→「编辑 林晚」→「添加造型」→ 表单出现「妆造间 · 挑一套造型」；点击 → 抽屉 4 页签，iframe `https://yingce.bonnei.com/wardrobe/?embed=1&target=appearance&lang=zh`，336 套；搜索「陶土午后」→ 1 套 → 主按钮「用这套妆造」→ 点击：造型外观 = 纯造型设定 **151 字**（`上装：象牙白丝缎衬衫…`，**无**「妆造要求：」前缀、**无**影棚/定妆照/画幅字样）；造型名由空自动带入 **「陶土午后」**（P1-2 联动生效，用户已填不覆盖由单测覆盖）；toast「已加入妆造：陶土午后」、抽屉关闭；点「确认保存」→ 页面出现「造型 1」「生成造型图」；DB `drama_casts` 该 look：`look_name=陶土午后`、`length(appearance)=151`、`parent_id` 指向林晚；全程 0 pageerror / 0 console error。
    - 清理：临时短剧 DELETE 成功（`deleted=true`，`GET /api/dramas` total=0）、临时管理员会话已删（`auth_sessions` 回 4）、本地 cookie/临时脚本/测试 JSON 已删、独立无头浏览器已关；测试站既有数据未动。说明：短剧「造型名联动」仅验证了新建造型空名带入，编辑已有造型不覆盖、超长截断由 `prompt-wardrobe.test.ts` 3 个用例覆盖；短剧起幅/段落/电商/画布节点入口共用同一抽屉未逐个重复点测（上一版已测同抽屉，本轮验证了共用抽屉行为）。
  - 生产上线未使用临时管理员会话做 UI 点测（同 digest 镜像 + 测试站同流程 E2E 为准）。
- **生产部署与发布（2027-01-01 00:14–00:16）**：
  - 备份：`/usr/local/sbin/huabu-backup.sh` 成功（exit 0），备份目录 **`/srv/backup/huabu/2027-01-01_001438`**：`huabu-postgres.dump` 9,377,107 B、`huabu-data.tgz` 282,622,005 B、`huabu-config.tgz` 2,176 B；上一份 2026-12-31_165858 仍在。
  - 静态站：同包上传 `/srv/huabu/wardrobe/`（1588 文件）；Nginx 备份 `/etc/nginx/sites-available/huabu-origin.conf.bak.pre-wardrobe-20270101` 后加 `/wardrobe` 路由，`nginx -t` 通过并 reload；公网 `https://huabu.bonnei.com/wardrobe/` 200（12,698b，标题「妆造助手 · 挑一套妆造，写进角色造型」）、`/wardrobe/data/wardrobe.json` 200（597,915b）、缩略图 webp 200、`app.js` 含 `miorning-wardrobe/1` 2 处。
  - 技能：生产 `/api/skills/install` 成功（临时管理员会话，用后即删）：skillId **`be4fd18120e0aa39f5f5d98700a32889`**，名称「妆造参考 · 336 套角色造型」、tag `creative`、status=1、source=1、is_private=f、18 文件、504,189 B、version_label=1；`auth_sessions` 3→3。
  - web 镜像：生产 `.env` 备份 `.env.bak.pre-wardrobe-20270101` 后仅改 `HUABU_WEB_IMAGE=docker.io/miaochi/huabu-web:v1.9.4-local.20270101-1`；`docker compose -f docker-compose.server.yml pull web && up -d web`；容器镜像 `sha256:c08ddf1f242c6eb218025cf74dc0b66cbafff6a6b7ec41055e31db4b1109600d`、RepoDigest `miaochi/huabu-web@sha256:03e25ff2…`，web **healthy**；backend 仍 `v1.9.4-local.20261230-1`（healthy，未重启/未迁移/未改库结构、计费、模型）；两机 `GET /api/health/ready` 均 ready=true；两机 web 常驻 digest/镜像 ID 一致。
  - 生产公网烟测：首页 `https://huabu.bonnei.com/` 200；同 digest 资产 `ReferencePickerDialog-pjAst2Ce.js` 含 `wardrobe:apply`；`/wardrobe/` 200 12698b、`wardrobe.json` 200 597915b、缩略图 webp 200。生产未用临时管理员会话点测抽屉（与测试站同镜像 digest，测试站已完成完整 E2E）。
- **回滚**：测试机/生产 `.env` 的 `HUABU_WEB_IMAGE` 改回 `docker.io/miaochi/huabu-web:v1.9.4-local.20261231-4` → `cd /srv/huabu && docker compose -f docker-compose.server.yml up -d web`（backend 仍 `v1.9.4-local.20261230-1` 不动）；撤 `/wardrobe/` 路由恢复 Nginx 备份并 reload（测试机 `yingce-origin.conf.bak.pre-wardrobe-20270101`、生产 `huabu-origin.conf.bak.pre-wardrobe-20270101`）；技能库停用/删除「妆造参考」技能；`/srv/huabu/wardrobe/` 可保留可移除。本次无数据库改动/无迁移。

## v1.9.4-local.20261231-4（功能：画风参考接入 + 统一「画面参考」抽屉第三页签「画风」）

- **基准**：`feature/style-reference`（`7e955bd7`，基于 `904b45f8`）合入 `dev`（本次提交）；只改前端，**后端/迁移/计费/模型未动**。
- **功能改动（按老板 2026-12-31 拍板的 11 条）**：
  - 新增 `web/src/components/composition/prompt-style.ts` + `web/test/prompt-style.test.ts`：画风写入独立单行块「**画风要求：`{core}`**」（2400 条 `core` 均无换行）；整段替换、重复段只留一段、`：`/`:` 兼容、末尾空两行追加、空 `core` 忽略、不写卡号；与「构图要求：」「表情要求：…」三段并存、互不覆盖；新增 10 项单测（与原构图/表情单测共 28 项全过）。
  - `web/src/components/reference/ReferencePickerDialog.tsx`：`REFERENCE_LIBRARIES` 增加 `{ kind:"style", label:"画风", title:"画风参考" }`（页签顺序 构图 / 表情 / 画风）；`ReferenceKind`、`readLastKind`、`baseFor`（`VITE_STYLE_BASE || /style/`）、`referenceEmbedUrl`（style 带 `mode`）、消息校验增加 `style:apply { core, cardId, name, family, familyId, familyName, group, variant }` → `applyStyleToPrompt` → `onApplied({kind:"style"})`；撤销 toast 文案按三 kind 区分（已加入画风：卡名 撤销），8 秒。
  - `web/src/components/canvas/canvas-cloud-agent-composer.tsx`：`referenceApplied` 增加 `style`；`activeStyle` 仅当提示词仍含 `画风要求：{core}` 时显示 chip「画风参考：卡名 ×」，独立移除只删画风段；发送时 Agent 同时带着构图/表情/画风要求。
  - `web/src/pages/workbench/workbench-composer.tsx`：灵感组「看图找参考 ›」条件与 `onOpenReference` 类型扩展到 `style`（点图片「风格」组的「看图找参考 ›」直达画风页签）。`workbench-presets.ts`：`WORKBENCH_INSPIRATIONS.video` 新增「风格」组 6 短语（极简高级感 / 清新日系 / 奢华质感 / 科技未来感 / 国潮配色 / 温暖生活感）+ 直达画风入口；图片「风格」组原 6 短语保留。
  - 其余现有入口（视频工作台「参考」、自由画布节点提示词面板、创作首页、短剧起幅画面 + 段落提示词、电商每图 + 主输入框）均共用同一 `ReferencePickerDialog`，自动获得「画风」页签，无需逐入口改代码。
  - 新增「画风助手 · 简版」静态页（`docs/Collect items/画风卡简版/`，宿主机 `/srv/huabu/style/`，**不进镜像**）：合并最新版 2400 卡（pack0 主站、pack1–3 DLC1–3、pack4 主站、pack5 DLC5；校验 2400 唯一、每包 400、每族 8、每大类 80、core 2400 唯一无换行；`cards.json` 2.4MB，**不导出 `fullPrompt`/`caseDescription`**）；纯图墙每页 48 张（缩略图优先、详情才载原图）；搜索支持原版口径 + 同义词别名（国风=232、动漫=240、蒸汽波=104、高级感=173、手绘风=288、3D=136 等）；轻筛选：30 大类 / 4 象限 / 6 资源包 / 15 题材 / 3 示例主体（标「仅示例」）；详情：大图、卡名/英文名/族/变体/示例主体、同族 8 变体一键切换、核心画风原文只读、复制（实测剪贴板 === `core`）、`usage`/`caution`、技法来源、F057 雨夜向提示；主按钮嵌入时「加入提示词」/「让 Agent 按此画风」→ `style:apply`；不展示 `fullPrompt`/`caseDescription`，不做抽卡/收藏/夜间/一键载入 DLC。
  - 新包：`docs/画风卡集成调研-20261231/画风参考技能包.zip`（99KB，32 个文件）：`SKILL.md` + `references/index.md`（常见意图→大类、30 大类→文件+300 族+选型关键词）+ 30 个大类文件（每类 80 张，共 2400 条 `core` 逐字、校验 0 缺失/0 重复、无 `fullPrompt`/`caseDescription`/示例锚定词）；技能规则：只取 1 张主卡的 `core` 逐字写「画风要求：{core}」，一条画面 1 主卡，禁示例主体/场景/1536×1024/红围巾，F057 例外提示，与构图/表情段并存；技能名「画风参考 · 2400 张画风提示词」，测试/生产技能库各安装一次，其他账号在技能库加入一次。
- **本地验证**：`bun run typecheck` 通过；`bun test test/prompt-style.test.ts test/prompt-composition.test.ts test/prompt-expression.test.ts` 28 pass / 0 fail；`bun run build` 通过（dist 产物 `ReferencePickerDialog-D45UMPVV.js` 含 `style:apply` 与 `画风要求`）；本地 `python3 -m http.server 8811` 走查画风简版页（2400 张、首屏 48、水彩 120、别名、大类 80、加载更多 96、详情字段、复制 === core、同族变体切换、F057 提示、0 个 ≥400 请求、0 报错）。
- **推送前验证**：`bun scripts/verify-before-push.mjs` **13 项、0 失败**（192.8s，并行 10）；跳过 `web:e2e`（无预演台改动）；本地未覆盖：Payment plugin 双架构、Agent golangci-lint v2.5.0（本机未装）、依赖 PG/Redis 的 5 个后端用例（由 CI 兜底）。
- **测试站部署与实测（2026-12-31 下午）**：
  - 静态站：`COPYFILE_DISABLE=1 tar -czhf - index.html app.js style.css data assets | ssh 192.168.2.6` 展开到 `/srv/huabu/style/`（**4822 个文件、213M**，含 2400 缩略图 + 2400 原图 + 18 张品牌图；原 `/srv/huabu/style` 不存在，无旧目录替换）；Nginx 备份 `yingce-origin.conf.bak.pre-style-20261231` 后插入 `location = /style` 301 + `location ^~ /style/`（root /srv/huabu、no-cache、try_files）；`nginx -t` 通过并 reload；公网 `https://yingce.bonnei.com/style/` 200（8893b）、`/style/data/cards.json` 200（2,395,066b）、`/style/assets/p0/thumbs/S0001.webp` 与 `p1/thumbs/S0449.webp`、`p5/thumbs/S2400.webp` 均 `image/webp` 200，`/style` → 301 `/style/`。
  - 技能：`docs/画风卡集成调研-20261231/画风参考技能包.zip`（99KB、32 个文件、解压 799,397b）上传 `/api/skills/install`（测试站临时管理员会话），公开、创意设计 tag、`status=1`；skillId 测试 `e1d4e2ae0f29f647fb07a1fe51f861d4`。**小影技能实测**：在测试站画布 `Ox1KgkztPE8o56w_SFLMT` 用自然语言（“请用画风参考技能，为绿色三层清洁海绵主图写中文提示词，想要清爽通透的日系水彩质感…只回复文字，不要创建/修改节点、不要生成图片视频”）→ **16 秒**完成；运行 `aga1f6d56bf1515d28676c89570a1e3622`；消息记录 seq147 含 `style-reference`（SKILL.md），seq148/149 含 `references/index.md`，seq150/151 含 `颜料与笔触.md`（大类文件），seq152 含 `S0723`；回复选用 **S0723 透明水彩·薄层轻染**（F091 透明水彩 / 薄层轻染；备选 S0721 透明水彩·疏笔留白），写出「画风要求：透明水彩绘画，纸白透过薄色层，水迹边缘与自然渗化清楚，少量干净轮廓，轻盈通透，避免数码塑料质感。以薄色或轻线为主，层层轻叠，边界柔中有硬，留白参与造型。」——与 `cards.json` 的 `S0723.core` **逐字一致**；该次运行画布写入 `cloud_agent_canvas_mutations` = **0**；回复未带 fullPrompt/示例主体/1536×1024。
  - 画风简版页测试站公网嵌入烟测（`/style/?embed=1&target=agent&mode=image`，640 视口）：`2400 张画风`、首屏 48、`is-embed`、页头隐藏、主按钮「让 Agent 按此画风」；快捷词「国风」→ 232 张（首卡 写意水墨·疏笔留白）；搜「动漫」→ 240 张（首卡 赛璐璐动画·大块明快）；S0449 详情 8 变体 + F057 说明；复制剪贴板 === `core`；加载更多 96；资源包 DLC5 → 400 张；**0 个 ≥400 请求、0 控制台报错**。
  - web 镜像：测试机 `.env` 备份 `.env.bak.pre-style-20261231` 后 `HUABU_WEB_IMAGE=-4`，`docker compose pull web && up -d web`；RepoDigest `miaochi/huabu-web@sha256:d036636839a6396959e6fd7e7cf1a51fff3c85a1cb488e9399fba7a60c112189`、容器镜像 `sha256:f6db4e3441e60285e49154bd11c171df8dff28f8cea1b4103f78574907619c4d`，web **healthy**，资产含 `ReferencePickerDialog-DTFTmgq0.js`（含 `style:apply`）；backend 仍 `v1.9.4-local.20261230-1` healthy。
  - **测试站 E2E 实测（v4 web + /style/ + 技能，全部通过；数据为临时夹具）**：
    - 小影 Agent：抽屉页签 `构图/表情/画风`；画风 iframe `https://yingce.bonnei.com/style/?embed=1&target=agent&mode=image`；S0961 写意水墨·疏笔留白 → 写入 `画风要求：…` 原文（不带 S0961），chip「画风参考：写意水墨·疏笔留白」，toast「已加入画风：写意水墨·疏笔留白」，抽屉关闭；再选构图 C001 + 表情 e017 → 三段各 1 块、三个 chip（构图参考/表情参考/画风参考），无串段；点「移除画风参考」→ 仅画风段消失、构图/表情保留、chip 移除；重选画风 S1201 后点 toast 撤销 → 恢复为移除后原文（构图+表情仍在）；清除其余 chip 后输入框为空。
    - 图片工作台：标题旁「参考」按钮；「风格」灵感组 6 短语 + 「看图找参考 ›」；点直达 → 抽屉选中「画风」、iframe `target=prompt&mode=image`；S1201 → 原文保留、提示词含 `画风要求：撕纸拼贴插画…`（完整 core 逐字）、不含 `1536×1024`/黑猫；撤销恢复原文；点通用「参考」→ 记住上次「画风」；与构图段并存（先清空后单独加构图验证 comp=1）。
    - 视频工作台：灵感组标签变为 `运镜/节奏/光影/氛围/表情/风格`（新增「风格」6 短语 + 直达）；点直达 → 抽屉选中「画风」、iframe `mode=video`；S2400 铅笔与三维·干笔旧纸 → 原文保留、`画风要求：铅笔与三维融合配方…` 写入。
    - 创作首页（图片模式）：`画面参考` → 页签 3 个 → 画风页签 S0001 → `画风要求：日光彩色负片观感…` 写入、原文保留；撤销恢复原文。
    - 短剧·起幅画面：编辑镜弹窗「起幅画面参考」→ 页签 3 个、iframe `mode=image`；S1201 写入 → 点保存 → 接口 `shots[0].imagePrompt` 与写入值完全相等（`画风要求：撕纸拼贴插画…`）；保存后该段进入重新撰写 queued（原有行为，已重置 ready 继续测）。
    - 短剧·段落视频提示词（内联）：页脚「参考」→ 页签 3 个、iframe `mode=video`；S1201 写入 → 立即保存到接口 `segments[0].videoPrompt`，`custom=true`、`promptStatus=ready`；撤销 → 接口 `videoPrompt` 为空；再选构图 C011 + 画风 S1201 → 接口同时含 `构图要求：…` 与 `画风要求：…` 各 1 块（尾部两段并存）；内容与原文一致。
    - 电商 Agent（临时项目）：每图画面描述「参考」→ 页签 3 个、iframe `mode=image`；S0001 → 原文保留 + `画风要求：日光彩色负片观感…`（1 块），toast「已加入画风：细颗粒日光负片·清透细颗粒」；再加构图 C011 → 构图/画风各 1 块、原文保留；撤销 → 回到仅画风版；主输入框「参考」→ S1201 → `画风要求：撕纸拼贴插画…`（85 字）写入、撤销恢复为空。
  - 清理：临时短剧 `ba861ebca153c4cb1b1efef3ac5c046c`（DELETE 成功）、临时电商项目行 `2b25e58b208aad97263ce7d8889c4157`（0 轮次，已删除，剩 3 个项目）、临时管理员会话（已删）、临时 cookie/夹具文件（已删）、本地预览服务（已停）；测试站自由画布 1 的 Agent 历史留有一条技能验证文字对话（无节点/提示词改动）。说明：自由画布节点提示词面板沿用同一 `ReferencePickerDialog`，本轮未改其代码、未单独重复点测（上一轮构图/表情版本已实测该入口通过）。
- **生产部署与发布（2026-12-31 下午）**：
  - 备份：第一次 `/usr/local/sbin/huabu-backup.sh` 因打包 `redis-data/appendonly.aof.*.incr.aof` 时文件正在变化而失败（未产生可用完整备份）；立即重跑成功，最新可用备份 **`/srv/backup/huabu/2026-12-31_165858`**（`huabu-postgres.dump` pg_restore 列表可读、`huabu-data.tgz` 276,923,883b 可读、`huabu-config.tgz` 9,361,559b 可读）；此前 15:35 备份仍在。
  - 静态站：生产 `/srv/huabu/style/` 上传（4822 文件、213M）；Nginx 备份 `huabu-origin.conf.bak.pre-style-20261231` 后加 `/style` 路由，`nginx -t` 通过并 reload；生产回源烟测 `/style` 301 → `/style/` 200 8893b、cards.json 200 2,395,066b、p0/p5 缩略图 webp 200。
  - 技能：生产 `/api/skills/install` 成功（公开、创意设计、`status=1`），skillId **`4d5a460f2e100b16432c9e8f04df38f5`**，32 个文件、799,397b；skillName「画风参考 · 2400 张画风提示词」；安装用临时管理员会话已删除，auth_sessions 恢复 3 条。
  - web 镜像：生产 `.env` 备份 `.env.bak.pre-style-20261231` 后仅改 `HUABU_WEB_IMAGE=-4`；`docker compose pull web && up -d web`；RepoDigest `miaochi/huabu-web@sha256:d0366368…`、容器镜像 `sha256:f6db4e34…`，web **healthy**；backend 两机仍 `v1.9.4-local.20261230-1`（healthy，未重启/未迁移/未改库结构、计费、模型）。
  - 两机对齐：测试机与生产机 web 常驻 RepoDigest 均为 `miaochi/huabu-web@sha256:d036636839a6396959e6fd7e7cf1a51fff3c85a1cb488e9399fba7a60c112189`、镜像 ID 均为 `sha256:f6db4e3441e60285e49154bd11c171df8dff28f8cea1b4103f78574907619c4d`、资产 `ReferencePickerDialog-DTFTmgq0.js`（含 `style:apply`）。
  - 生产公网烟测：`https://huabu.bonnei.com/style/?embed=1&target=agent&mode=video`（640 视口）：`2400 张画风`、首屏 48、`is-embed`、主按钮「让 Agent 按此画风」；「国风」232 张、「动漫」240 张；S0449 详情（8 变体、F057 说明、`画风要求` 原文）→ 切换「硬调粗颗粒」变体成功；复制剪贴板 === `core`、toast「已复制：仅含核心画风（原文）」；**0 个 ≥400 请求、0 控制台报错**；生产首页 `https://huabu.bonnei.com/` 200（标题「创作 - 影策」），页面加载了 `ReferencePickerDialog` 新资产。生产未用临时管理员会话点测抽屉（无测试账号写入）；抽屉/入口行为以测试站同镜像 E2E 为准。
  - **GitHub Actions / Docker Hub**：推送 `dev`（`904b45f8..ea4425ee`，2 个提交）与 lightweight tag **`v1.9.4-local.20261231-4`**（指向 `ea4425ee86f432fc2bf4b1792901597efcea7bcb`）；`huabu-release` run **52934305845 success**（headSha ea4425ee、headBranch v1.9.4-local.20261231-4、release job success）；Docker Hub 同 tag linux/amd64：
    - `miaochi/huabu-web:v1.9.4-local.20261231-4` digest `sha256:d036636839a6396959e6fd7e7cf1a51fff3c85a1cb488e9399fba7a60c112189`（amd64 `sha256:611079daf5034a547364e2ffe88627481995e4a864f92516d6982bf82d779b66`，约 172MB）；
    - `miaochi/huabu-backend:v1.9.4-local.20261231-4` digest `sha256:99f50b90b5b38f66a311b0335989ade301c7c8d942876edbd19a37903a45ba70`（amd64 `sha256:111cfe69cb2691e54bbea0f0d4c58ead54b4d9a4a1d0afde2c1e1a10859f7c5e`，约 212MB；本次后端源码未改，两机 backend 仍运行 20261230-1）。**画风参考已正式发布并两机上线，本次集成结束。**
- **回滚**：两机 `.env` 的 `HUABU_WEB_IMAGE` 改回上一 tag（测试站/生产当前 `v1.9.4-local.20261231-3`）→ `docker compose -f docker-compose.server.yml up -d web`；撤 `/style/` 路由恢复 Nginx 备份并 reload（测试 `yingce-origin.conf.bak.pre-style-20261231`、生产 `huabu-origin.conf.bak.pre-style-20261231`）；技能库停用/删除「画风参考」技能；`/srv/huabu/style/` 可保留可删；本次未改数据库结构/无迁移/无计费与模型改动。

## v1.9.4-local.20261231-3（功能：表情参考接入 + 构图/表情合并为统一「画面参考」抽屉）

- **基准**：`feature/reference-center`（`2b1bcc4d`，基于 `c370c95a`）合入 `dev`（本次提交）；只改前端，**后端/迁移/计费/模型未动**。
- **功能改动（统一参考入口，按老板拍板：合并，以后新增参考项目只加页签）**：
  - 新增 `web/src/components/reference/ReferencePickerDialog.tsx` + `reference-picker.css`：**一个「画面参考」抽屉**，抽屉头部页签「构图 / 表情」；`REFERENCE_LIBRARIES` 数组即未来参考项目的扩展点（每加一项 = 一项配置 + 一个独立静态页）；记住上次使用的页签（localStorage `huabu.reference-picker.lastKind`，首次构图）；通用按钮默认沿用上次，灵感标签/指定入口用 `initialKind` 直达对应页签；iframe 按页签加载 `/composition/` 或 `/expression/`；校验 origin/contentWindow 与消息类型；写入后关闭抽屉并显示 body 底部居中的撤销 toast（8 秒）；删除旧 `CompositionPickerDialog.tsx` / `composition-picker.css`。
  - 新增 `web/src/components/composition/prompt-expression.ts` + `web/test/prompt-expression.test.ts`：表情写入为独立多行块「表情要求：…」（按标题行起、到下一个「…要求：」段标题或末尾；整块替换、不重复叠加、保留用户原文与「构图要求：」段；无卡号；移除只删表情块）。`prompt-composition.ts` 不变（单行块）。
  - **所有入口改为统一的「参考」按钮**（不再有单独的「构图参考」按钮）：小影 Agent 输入框（工具栏按钮 `aria-label="画面参考"`；chip 仍分「构图参考：卡名 ×」「表情参考：卡名 ×」独立显示/移除；`onApplied` 分 kind 处理）；图片/视频工作台 `PromptSection`（标题旁「参考」按钮；灵感标签里的入口统一为「看图找参考 ›」，点构图组/表情组分别直达对应页签）；自由画布节点提示词面板（图片/视频节点头部「参考」）；创作首页图片/视频模式（底部「参考」）；短剧 `ShotFields`「起幅画面」与 `SegmentPrompt`（内联+段落详情弹窗，段落默认 `mode=video`）；电商 Agent 每图「画面描述」与主输入框（`mode=image`）。各入口把 `mode` 传给参考抽屉，表情页据此预选单帧/视频，用户仍可在页内切换。
  - **图片/视频工作台新增「表情」灵感标签组**（image 6 短语：浅浅微笑/露齿笑/强颜欢笑/委屈忍泪/惊讶/嫌弃；video 6 短语：浅浅微笑/忍泪/强颜欢笑/惊讶/嫌弃/暴怒），短语点击仍走既有短语开关；标签末尾「看图找参考 ›」直达表情页签。
- **配套（不进 app 仓库 / 不进镜像）**：
  - 新增「表情助手 · 简版」静态站：`docs/Collect items/表情台简版/`（`index.html / app.js / style.css / data/cards.json / data/atlas.css / build_data.cjs / assets -> 原版图集`）。由原版 1152 条数据生成（原文 `actions`/`promptEn`/`dynamic`/`use`/`avoid` 不改写），纯图墙（每页 48、加载更多）+ 搜索（原版 13 组 aliases + 8 个快捷词 + tags/AU/en/actions 等）+ 轻筛选（6 情绪家族、3 尺度）+ 详情（大图 sprite、同组变体、适用/别演过了、AU）+ **中/EN × 单帧/视频 × 力度 1–5**（默认=卡面 intensity；输出与原版 `makePrompt`+`expressionOnly` 逐字一致）+ 复制/「加入提示词」/「让 Agent 按此表情」postMessage `expression:apply`；含 `?embed=1&target=prompt|agent&mode=image|video&lang=zh|en` 嵌入模式。**图集 CSS 变量用相对页面根的 `assets/...`（不能用 `../assets`，自定义属性在页面上解析，曾导致 404）**；`data/atlas.css?v=20261231-2`。
  - 「表情参考 · 1152 张表演动作」技能包：`docs/表情台集成调研-20261231/表情参考技能包.zip`（约 82KB；`SKILL.md` + `references/index.md` + 6 个 `family-*.md`（中）+ 6 个 `en-*.md`（英））；按 6 个情绪家族分层读取（单文件中 1.2–3.9 万字，英文按需才读）；规则：逐字用原版 actions/promptEn + 力度文案（+ 视频动作过程与稳定句）、不改写、不带人物外观/画幅/机位/场景/光/风格、use/avoid/tags/AU/卡号不进提示词、用户已有表情要求优先、与构图要求互不覆盖、交稿注明卡号+卡名。生成脚本 `docs/表情台集成调研-20261231/build_expression_skill.py`。
- **验证（本地）**：`bun test test/prompt-expression.test.ts test/prompt-composition.test.ts` 18/18；`bun run typecheck` 通过；`bun run build` 通过；改动文件 prettier/eslint 通过。
- **验证（构建）**：本机 `docker buildx build --platform linux/amd64 -f Dockerfile -t miaochi/huabu-web:v1.9.4-local.20261231-3 --load .` 成功。
- **验证（测试站，`v1.9.4-local.20261231-3` + `/expression/` 静态站 + 技能已装）**：
  - 表情简版：1152 条、每页 48+加载更多；搜「忍住别哭」= e017 受伤 / e019 泪眼 / e020 忍泪；「被认可的开心」找到同组 4 档；e017 中/EN × 单帧/视频 × 力度 2/4 输出与原版逐字一致；图集请求 0 个 404；`/expression/`、`cards.json`、`atlas.css`、webp 全 200。
  - 统一参考抽屉（小影 Agent）：按钮 `画面参考` → 页签「构图/表情」；表情页 `iframesrc=/expression/?embed=1&target=agent&mode=image&lang=zh`；选 e017 并切视频+力度 4 → 写入 `表情要求：…动作幅度：明显、强烈但不变形。…动作过程：…`；chip「表情参考：受伤」；toast「已加入表情：受伤 撤销」；撤销清空；再测：先构图 C001 后表情 e017 → 两段并存（各 1 块）、chip 两个；移除表情 chip 只删表情段，构图段保留；再移除构图 chip 清空；页签记忆（再次打开为上次选定页签）正常；0 报错。
  - 图片工作台：aside 按钮为「参考」「清空」；灵感标签「背景/光线/构图/表情/风格」；构图组末尾「看图找参考 ›」直达构图页签（src `/composition/...`）；表情组 6 短语 + 「看图找参考 ›」直达表情页签（mode=image）；选 e017 追加（原文保留、表情块 1、无动作过程）；通用「参考」沿用上次页签；切构图选 C001 后两段并存各 1 块；撤销回表情-only；全部 0 报错。
  - 视频工作台：aside「参考」；灵感标签「运镜/节奏/光影/氛围/表情」；表情组入口 src `mode=video`；选 e017 → 自动带 `动作过程：听见话语…` 与停留收回句。
  - 创作首页：图片模式按钮 `aria-label="画面参考"`；src `target=prompt&mode=image`；选 e017 保留原文、写入表情要求；撤销恢复原文；草稿已清空。
  - 自由画布节点面板：选中图片节点→头部 `aria-label="画面参考"` 按钮（文本「参考」）→ 抽屉打开（页签正常）→ Esc 关闭且节点提示词未变。
  - 短剧（临时项目 `39ce26996dcd068c13b15f3182a2c908`，测完 API 已删，`/api/dramas` 回到 0）：起幅画面弹窗 `aria-label="起幅画面参考"` → 表情页签（src mode=image）→ e017 写入无动作过程 → 点保存 → API `imagePrompt` = 「表情要求：眉头内侧轻抬并向中间靠拢，嘴角小幅下沉，双唇闭住。\n\n动作幅度：克制、低幅度。」；片场内联段落「参考」→ 表情页签（src mode=video）→ e017 → textarea 与 API `videoPrompt` 立即保存（含表情要求/动作幅度/动作过程/停留收回，custom=true, ready）→ 撤销后 textarea 与 API 都为空；再选构图 C011 → API 存构图要求；再选表情 e019（泪眼）→ API 同时存在构图要求与表情要求（各 1 块，video 有动作过程，动作原文为 e019 原版「内眉轻抬，下眼睑略收紧，眼眶湿润，双唇微抿。」+ 力度自然 + 动作过程）；段落详情弹窗内「参考」按钮存在（1 个）。注：临时夹具无模型配置，保存分镜导致段提示词进入既有自动重写队列（queued）使按钮短暂置灰，DB 将测试分段重置为 ready 后继续验证（非本次功能问题）。
  - 电商 Agent（临时项目 `f71faf00243b969aedc611d651afeca9`，仅策划未生成图片，测完删 DB 行，`ecommerce_projects` 回到 3 条）：每图画面描述「参考」按钮 → 表情 e017 追加（原文保留、块 1、无动作过程）→ 再选构图 C011 → 两段并存各 1 块 → 撤销回表情-only；主输入框「参考」按钮 → 表情 e017 追加 → 撤销恢复原文；0 报错。
  - **表情技能自动使用**：小影在测试站收到“请用表情参考技能，为这一镜写一条中文视频提示词（只回复文字，不创建/修改节点、不生成图片视频）…”；run `ag9cbc44b9851e252c6ee394a9c9c3c632`（completed，`canvas_id=Ox1KgkztPE8o56w_SFLMT`，**cloud_agent_canvas_mutations = 0**）：消息记录确认读取 `expression-reference`（SKILL.md）与 `family-sad.md`（seq 138/141 等，共 6 条提及），12 秒回复用了 **e020 忍泪**（悲伤脆弱·自然表情·默认强度 3/5；备选 x0091 忍着鼻酸·克制），写出「表情要求：内眉抬起并收拢，下眼睑紧，双唇相压，下巴向上顶起。\n\n动作幅度：自然、清晰可读。\n\n动作过程：眼眶发紧 → 双唇压住并抬下巴 → 慢慢吸气保持不哭。动作出现后短暂停留，再自然收回；保持呼吸与面部结构稳定。」——与 `e020.actions`、`e020.dynamic` 及默认 intensity 3 对应幅度逐字一致，含视频过程句。该次为测试站自由画布 1 的 Agent 对话，仅文本回复，无画布写入；会话记录留在测试站测试画布历史中（未删，因非节点/提示词数据）。
  - 测试站临时管理员会话与本地 cookie 已删除（临时短剧项目、临时电商项目行已删）；技能 `表情参考 · 1152 张表演动作` 留在测试站技能库（skillId `b4c6bb0556d4149e6928b3f76343045f`，公开、创意设计、管理员库 agentMode=auto）。
- **验证（生产机前置，2026-12-31 下午）**：升级前手动备份 `/srv/backup/huabu/2026-12-31_153533`（pg_restore --list 可读、data tgz OK）；生产 Nginx 备份 `huabu-origin.conf.bak.pre-expression-20261231` 并加 `/expression/` 路由（`nginx -t` 通过后 reload）；上传表情简版静态站到 `/srv/huabu/expression/`（38MB、122 文件）→ 公网 `https://huabu.bonnei.com/expression/` 200、cards.json 200（1,016,815B）、atlas.css 200（5,357B）、atlas-1.webp 200、`/expression` 相对 301 `/expression/`；用生产临时管理员会话装同一技能包（skillId `e0cefc276f716de57e3cc17e6bcbac51`，公开、创意设计，管理员库 auto；`/api/skills/added` 已含），装完删除临时会话与本地 cookie（生产 `auth_sessions` 回到 3 条）。
- **推送前验证**：`bun scripts/verify-before-push.mjs` 第一次 13 项中 `web:test` 有 1 项独立测试（`canvas-prompt-font-slider` 的子进程 15s 超时，与本次改动无关）在并行负载下偶发失败；该用例单独运行通过，复跑整脚本 **13 项、0 失败**（191.2s；跳过 web:e2e 无预演台改动；本地未覆盖 Payment plugin 双架构 / golangci-lint / 需 PG+Redis 的 5 个后端用例，由 CI 兜底）。
- **发布（GitHub Actions / Docker Hub，2026-12-31 下午）**：
  - 推送 `dev`（`c370c95a..67315214`，2 个提交）与 lightweight tag `v1.9.4-local.20261231-3`（指向 `67315214f41097b3f3f92101ffe651b6b56a7172`）；`huabu-release` run **52925582603 success**（headSha 67315214，release job success）。
  - Docker Hub 同 tag 已推送（linux/amd64）：`miaochi/huabu-web:v1.9.4-local.20261231-3` digest `sha256:9c69acea501f432dbf473bdc1810cd52fef675641bd533677c387c709e86190d`（amd64 镜像 digest `sha256:89af3c61…`，约 172MB）；`miaochi/huabu-backend:v1.9.4-local.20261231-3` digest `sha256:e1efbaab1fd8127e65fbf05148bde1f34c4bfc6750cb7462b4c38d0739a21e4d`（amd64 `sha256:1f0b3422…`，约 212MB）。本次后端源码未改，两机 backend 仍运行 `v1.9.4-local.20261230-1`（healthy，未重启/未迁移）。
  - 两机对齐 registry 镜像：测试机与生产机各执行 `docker compose -f docker-compose.server.yml pull web && up -d web`；拉取后两机常驻 RepoDigest 均为 `miaochi/huabu-web@sha256:9c69acea…`、镜像 ID 均为 `sha256:93f979ef9a9c364d8c9a8da4c0eef12919e14f812ce4c11d38aeb186e9d3cf71`、容器运行该镜像，web healthy；backend 两机仍 `v1.9.4-local.20261230-1` healthy。生产 `.env` 备份 `.env.bak.pre-reference-20261231` 后仅改 `HUABU_WEB_IMAGE=-3`。
  - 生产公网验证：`https://huabu.bonnei.com/`、`/composition/`、`/expression/`、`/expression/data/cards.json`、`/expression/assets/v3/atlas-1.webp` 均 200；生产容器含 CI 新构建的 `ReferencePickerDialog-DNqa53Ue.js` / `JKMZ4y_x.css`；浏览器烟测 `https://huabu.bonnei.com/expression/?embed=1&target=agent&mode=video&lang=zh`：48 张首屏 / 1152 个表情、is-embed、搜「忍住别哭」=3 张、e017 详情为「变化 / 视频」+ 中文字面含动作幅度与动作过程、主按钮「让 Agent 按此表情」、0 个 ≥400 请求、0 error。
- **回滚**：单机 web 回退：`/srv/huabu/.env` 的 `HUABU_WEB_IMAGE` 改回 `v1.9.4-local.20261231-2` → `docker compose -f docker-compose.server.yml up -d web`（回到仅构图-旧入口版本；backend 仍 20261230-1）；新功能级回退——撤 `/expression/` 路由恢复 Nginx 备份并 reload，技能库停用/删除「表情参考」技能，`/srv/huabu/expression/` 可保留可删；本次未改数据库结构，无数据迁移/数据风险；生产备份 `/srv/backup/huabu/2026-12-31_153533`。

## v1.9.4-local.20261231-2（功能：构图参考 P1 接入短剧制作与电商 Agent；撤销提示条修正）

- **基准**：`feature/composition-p1` 合入 `dev`（本次提交，基于 `594af1b0`）；只改前端，**后端/迁移/计费/模型未动**；此 tag 为准备上生产的完整版本（含 P0）。
- **改动**：
  - 撤销提示条：`CompositionPickerDialog` 的「已加入构图…撤销」改用 `createPortal(document.body)` 挂到 body 底部居中（`bottom: 28px`），避免在电商 Agent/工作台被顶部栏遮挡或被带 transform 的 Agent 面板裁住；`composition-picker.css` 同步。P0 各入口与 P1 共用。
  - 短剧制作：
    - `web/src/pages/projects/studio/pipeline-board.tsx` + `pipeline-board.css`：分镜编辑弹窗「起幅画面」标签右侧新增「构图参考」小按钮（`aria-label="起幅画面构图参考"`），打开共享抽屉；回填 `draft.imagePrompt`（点保存才写入分镜）。
    - `web/src/pages/projects/studio/segment-dialog.tsx`：`SegmentPrompt` 在「AI 撰写/重新撰写」旁新增「构图参考」按钮（片场内联卡片与段落详情弹窗两处均显示）；选卡后写入 `draft` 并调用既有 `savePrompt` 立即保存（与 AI 撰写应用同一保存路径），撤销同理恢复并保存；`editingDisabled` 时按钮禁用。
  - 电商 Agent（`web/src/pages/ecommerce/index.tsx`、`composer.css`）：
    - 方案审阅：每张图「画面描述」标题右侧新增「构图参考」小按钮（仅 `!image.taskId` 可编辑时显示；已生成/已提交的图不显示），回填 `updateImage(image.id, { prompt })`。
    - 主输入框：构图参考按钮放在「示例」旁（`ecs-prompt-meta-tools`），回填 `changeComposerInstruction(...)`，与手打描述同一状态通路。
- **验证（本地）**：`bun run typecheck` 通过；`bun test test/prompt-composition.test.ts` 9/9；`bun run build` 通过；改动文件 prettier/eslint 通过（`segment-dialog.tsx`、`ecommerce/index.tsx` 因包裹 Fragment 重排缩进）。
- **验证（构建）**：本机 `docker buildx build --platform linux/amd64 -f Dockerfile -t miaochi/huabu-web:v1.9.4-local.20261231-2 --load .` 成功（第二次为通知条 portal 修复后重建同一 tag）；`docker save | ssh docker load` 到测试机，`.env` 备份 `.env.bak.pre-composition-20261231-2` 后 `HUABU_WEB_IMAGE` 改为 -2，重建 web；backend 仍为 `v1.9.4-local.20261230-1`。
- **验证（测试站）**：
  - 短剧（临时项目 `13d5869def6c64e1e67305b4fb4de702`：API 建最小项目 + 一镜一段，并在 DB 将测试分段 `prompt_status` 置 `prompts/ready` 后验证；完成后已 API DELETE，`/api/dramas` 回到 0）：片场段落的提示词「构图参考」→ 选 C011 → textarea 与 API `videoPrompt` 立即写入「构图要求：唯一主体的视觉中心位于画面正中央…」并保存（custom=true），点撤销后 textarea 与 API 均恢复空；分镜编辑弹窗「起幅画面」选 C276 → 写入 → 点「保存」→ API `imagePrompt` = 「构图要求：中央小亮块被周围暗区包围，主体在亮块中；外围不增加同强度的亮点。」；段落详情弹窗（非内联 `SegmentPrompt`）在提示词就绪时按钮可用，选 C001 → 写入并保存 `videoPrompt` = 原版 core，custom=true。均 0 报错。
  - 电商 Agent（测试站新建临时草稿：上传测试商品图 → 跳过选方向 → 「确认并策划」（只出方案，未生成图片；临时项目 `517b938e4b5fc8604fda3dcb4f61289d`，status=awaiting_confirmation，测完已删 DB 行，`ecommerce_projects` 回到 3 条）：每图「画面描述」旁出现「构图参考」→ 选 C276 追加（原文保留、块数 1）→ 再选 C011 替换（C276 消失、块数 1）→ 点撤销回到 C276 版本；主输入框「构图参考」选 C011 追加 → 撤销恢复原文；均 0 报错。
  - P0 回归（portal 修复后）：图片工作台选 C011 追加 → 底部居中 toast `[601,925,239,48]` → 撤销恢复原文；小影 Agent 输入框选 C001 → 写入 + chip → toast `[578,925,285,48]` → 撤销清空。均通过。
- **验证（生产机）**：先手动备份 `/srv/backup/huabu/2026-12-31_102842`（pg_dump 267MB 可被 `pg_restore --list` 读取、data tgz 校验通过、config tgz 含 .env 与 compose）→ 生产机备份 `/etc/nginx/sites-available/huabu-origin.conf.bak.pre-composition-20261231` 并加 `/composition/` 静态路由（`absolute_redirect off`，`/composition` → 相对 301 `/composition/`）→ `nginx -t && systemctl reload nginx`；拷贝构图静态站到 `/srv/huabu/composition/`（39MB、667 文件）→ 公网 `https://huabu.bonnei.com/composition/` 200、cards.json 200、webp 图片 200。生产 `.env` 备份 `.env.bak.pre-composition-20261231-2`，仅把 `HUABU_WEB_IMAGE` 改为 `docker.io/miaochi/huabu-web:v1.9.4-local.20261231-2` → `docker compose -f docker-compose.server.yml up -d web`；web healthy、backend 仍为 `v1.9.4-local.20261230-1`（healthy，schema 134/134、ready=true，未迁移、未改库结构/计费/模型）；新资源 `CompositionPickerDialog-C530UfAj.js` / `Ujbh3Jlt.css` 在生产公网 200，`web-data/assets` 中 app-bootstrap / canvas-cloud-agent-panel / create / detail / ecommerce 等入口 chunk 均引用新组件；生产公网浏览器烟测：`/composition/?embed=1&target=agent` 330 张、is-embed 生效、C276 原文与「让 Agent 按此构图」按钮正确，`https://huabu.bonnei.com/` 已加载新版并可见「构图参考」按钮（浏览器原登录态；只读、未改生产业务数据）。同时用生产临时管理员会话把「构图参考 · 330 张画面构图」技能包装入生产技能库（skillId `67f540ce162ebd1b1dab28121757d153`，公开、创意设计，管理员技能库 `agentMode=auto`，与测试站同一 41KB 技能包），装完已删除临时会话与本地 cookie（auth_sessions 回到 3 条）。
- **发布（GitHub Actions / Docker Hub，2026-12-31 下午）**：
  - 推送 `dev`（`6cc60140..7981acff`，4 个提交）与 lightweight tag `v1.9.4-local.20261231-2`（指向 `7981acff20a483c74b343d554657c4450967481c`）；`huabu-release` run `52919347199` success（release job success，约 3 分 17 秒）。
  - 推送前验证：`bun scripts/verify-before-push.mjs` 13 项、0 失败（193.6s）；跳过 web:e2e（无预演台改动）；本地未覆盖：Payment plugin 双架构、golangci-lint、需 PG/Redis 的 5 个后端用例（由 CI 检查，本次 Actions success）。
  - Docker Hub 同 tag 已推送（linux/amd64）：`miaochi/huabu-web:v1.9.4-local.20261231-2` digest `sha256:d8e0551203cb3f8bfb6e9b8e8727ec2be00ef7cde6918c908b16f75351d0e2db`（约 172MB）；`miaochi/huabu-backend:v1.9.4-local.20261231-2` digest `sha256:9551bb94e9b96889d5eeb5fc0a097c53b555109a16d6f0d3c8f93169bcbcd462`（约 212MB）。后端源码本次未改，两机 backend 仍运行 `v1.9.4-local.20261230-1`（healthy，未重启/未迁移）。
  - 两机对齐 registry 镜像：测试机与生产机各执行 `docker compose -f docker-compose.server.yml pull web && docker compose -f docker-compose.server.yml up -d web`；拉取后 RepoDigest 均为 `miaochi/huabu-web@sha256:d8e05512…`、镜像 ID 均为 `sha256:bfc1825afecf6…`、运行容器 ID 一致；web 健康（约 30s 内 healthy）；生产公网 `https://huabu.bonnei.com/`、`/composition/`、`/composition/data/cards.json` 与测试站公网均 200；新构建资源 `CompositionPickerDialog-Du21DMvJ.js` 存在，生产 `app-bootstrap` / `canvas-cloud-agent-panel` / `create` / `detail` / `ecommerce` / `image-workbench-page` 等 chunk 均引用该新组件。
- **回滚**：测试机 `.env` 的 `HUABU_WEB_IMAGE` 改回 `v1.9.4-local.20261231-1`（仅 P0）或 `v1.9.4-local.20261230-1`（旧版）后 `docker compose up -d web`；Nginx 与技能回滚同 v1.9.4-local.20261231-1 条目。

## v1.9.4-local.20261231-1（功能：构图参考接入影策各创作入口 + 小影技能）

- **基准**：上游 `v1.9.4`（`d331eca9e96c9652cefa8d1f2a908f5180bae90e`）+ 本地二开 `6cc60140`；功能分支 `feature/composition-helper` 合入 `dev`（本次提交）。只改前端，**后端未改、未迁移、未动计费与模型**。
- **功能改动**：
  - 新增共享抽屉组件 `web/src/components/composition/CompositionPickerDialog.tsx` + `prompt-composition.ts` + `composition-picker.css`：同源 iframe 嵌入独立构图图墙（`/composition/?embed=1&target=agent|prompt`），接收 `postMessage({type:"composition:apply", core, cardId, name, mode})`；写入规则：保留用户原文，已有「构图要求：…」段整段替换、否则末尾空行追加；不写卡号；8 秒撤销提示；示范图不进入参考图/生成流程。
  - **Agent 助手「小影」**（`canvas-cloud-agent-composer.tsx`，全站共用：自由画布、创作首页 Agent 模式、短剧制作台小影）：工具栏新增「构图参考」按钮；选卡后把 `构图要求：{当前用途文本}` 写进给 Agent 的指令，并在输入框上下文行显示可移除 chip「构图参考：卡名 ×」。
  - **图片/视频工作台**（`PromptSection` + `image-workbench-page.tsx`）：标题旁「构图参考」按钮；图片页「构图」标签末尾新增「看图找构图 ›」；回填 `prompt`，同时覆盖 `/toolbox/image` 与 `/toolbox/video`。
  - **自由画布节点提示词面板**（`canvas-node-prompt-panel.tsx`）：图片/视频节点头部「润色」旁新增「构图」按钮，回填节点提示词。
  - **创作首页**（`creation-workspace.tsx`）：图片/视频模式底部「优化」旁新增「构图」按钮，回填输入框。
  - 单测 `web/test/prompt-composition.test.ts`（9 项：追加、替换、半角冒号、去重、空 core、移除恢复、重复选卡稳定）。
- **配套（不进镜像）**：
  - 构图卡简版页面（`docs/Collect items/构图卡简版/`）新增 `?embed=1&target=agent|prompt` 嵌入模式：隐藏页头/引导/页脚，详情主按钮为「加入提示词」或「让 Agent 按此构图」，通过 `postMessage` 回传当前用途文本并关闭；独立访问保持原样。资源引用加 `?v=20261231-embed`。
  - 测试站宿主静态目录 `/srv/huabu/composition/`（39MB、663 文件）+ Nginx `location ^~ /composition/`；升级影策镜像不影响该目录。
  - 「构图参考」技能包（`docs/构图卡集成调研-20261231/构图参考技能包.zip`：`SKILL.md` + 330 张卡的原版 `core` 检索文件）上传测试站技能库，公开、标签创意设计；管理员技能库中 `agentMode=auto`。不改源码、随升级保留。
- **验证（本地）**：`bun run typecheck` 通过；`bun test test/prompt-composition.test.ts` 9/9 通过；`bun run build` 通过；改动文件 eslint 0 error、prettier 通过（3 个既有页面文件只重排本次包裹的 JSX 缩进）。
- **验证（构建）**：本机 `docker buildx build --platform linux/amd64 -f Dockerfile -t miaochi/huabu-web:v1.9.4-local.20261231-1 --load .` 成功（仅 web 镜像，约 2–3 分钟）；`docker save | gzip | ssh docker load` 到测试机。**未推送 GitHub、未推 Docker Hub、未发版到生产**。
- **验证（测试站）**：`.env` 备份 `.env.bak.pre-composition-20261231` 后仅把 `HUABU_WEB_IMAGE` 改为新 tag → `docker compose up -d web`，web 健康；backend 仍为 `v1.9.4-local.20261230-1`。Playwright 实测（临时管理员会话，用后已删）：
  - 小影输入框：按钮 → 抽屉 330 张 → 选 C001 → 输入框出现原版 `构图要求：主体置于左下三分交点…`；chip 显示「构图参考：左下三分·向内看」；chip × 移除后恢复空；再选卡出现「已加入构图…撤销」，撤销恢复。
  - 图片工作台：原描述保留；追加后「构图要求」块仅 1 处；再选 C011 替换成功（C001 消失）；撤销回到上一版；「构图」标签有「看图找构图 ›」；视频工作台同按钮可开抽屉。
  - 创作首页：图片/视频模式出现「构图」按钮；追加、撤销恢复原文。
  - 自由画布节点面板：选中图片节点后头部出现「构图」按钮；点击开抽屉 330 张；Esc 关闭不修改提示词。
  - 技能自动使用：小影对「请用构图参考技能写一条 9:16 图片提示词」的请求，run `agc7ef0b3a099a137b148230ed4d4a1e86` 记录证实读取了 `SKILL.md` 与 `references/composition-cards.json`，选用 C276 中央亮岛，答案含 `构图要求：中央小亮块被周围暗区包围，主体在亮块中；外围不增加同强度的亮点。`（与卡片 `core` 逐字一致），并注明卡号+名称+分类/情绪；21 秒完成、未生成图片。控制台 0 报错。
- **回滚**：测试站把 `/srv/huabu/.env` 的 `HUABU_WEB_IMAGE` 改回 `docker.io/miaochi/huabu-web:v1.9.4-local.20261230-1` → `cd /srv/huabu && docker compose -f docker-compose.server.yml up -d web`。若要撤掉构图静态站路由：恢复 `/etc/nginx/sites-available/yingce-origin.conf.bak.pre-composition-20261231` → `nginx -t && systemctl reload nginx`；`/srv/huabu/composition/` 可保留可移除。技能可在技能库停用/删除。生产未变。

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
