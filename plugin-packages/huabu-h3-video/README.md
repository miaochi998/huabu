# huabu H3 自建 GPU 视频（v1.2.0 · Pika Flex 6 步）

该插件把影策统一视频请求转换为 `huabu-h3-video` 自建网关的异步视频任务，网关在 AutoDL RTX 5090 的 ComfyUI 上运行 **H3 · Pika Flex 6 步**（官方 MiniMax H3 FL2VA 基座 + Pika 官方 FL2VA LoRA，6 步 lcm/ManualSigmas 采样）：

- **文生视频**（无参考图）：Pika Flex FL2VA T2V 工作流；
- **首帧图生视频**（1 张首帧）：Pika Flex FL2VA 首帧工作流，首帧作为第一帧条件；
- 画幅：**16:9 / 9:16**；
- 输出：H3 原生约 1MP（0.98MP，短边 768px）——16:9 为 **1344×768**，9:16 为 **768×1344**；能力配置里的 `720p` / `960p` 为兼容影策既有选项，**两个标签都映射到原生 768p 输出**（比旧 FastH3 低清首采再放大更利于包装小字与结构保真）；
- 时长：**4–8 秒**（整数，默认 5 秒；按 H3 的 17k+5 帧网格 @24fps 对齐，5 秒 = 124 帧 / 5.17s），带 32kHz 立体声；
- 采样：Pika 官方 6 步 `lcm` + `ManualSigmas("1.0, 0.972973, 0.923077, 0.8, 0.571429, 0.333333, 0.0")`，CFG 1.0；不叠加任何 Turbo/Lightning。
- 单卡串行；2026-12-22 测试站同题产品镜头实测：官方原版 Ref2VA 25 步 395 秒，Pika Flex 6 步 107 秒。
- 首帧图片由影策自动发布为带签名的公网 URL（`requiresPublicMediaUrls=true`），网关下载后上传到 ComfyUI input。

## 测试站模型

- 模型名（对用户和智能体）：**H3**；模型 ID / 上游模型 ID：`fasth3_0921`（保持原 ID，不新增模型）；
- 协议：`huabu-h3-video`；渠道 API Key = 自建 H3 网关令牌（不是 AutoDL Token）；
- 能力：`text_to_video`、`image_to_video`（单张首帧）；`maxImages=1`；画幅 `16:9`、`9:16`；兼容分辨率标签 `720p`、`960p`（均输出 H3 原生 768p）。

## 已知说明

- 2026-12-22 A/B：用真实产品首帧 + 包装/海绵裁切参考图，官方 Ref2VA 25 步与 Pika Ref2VA 6 步的包装大小字、袋型/海绵结构均大幅优于旧 FastH3；极小图标下的约 12px 文字仍无法可靠恢复。详见 `docs/H3优化版本A-B测试报告-2026-12-22.md`。
- 本插件当前仅暴露文生视频与单张首帧图生视频；测试站 H3 当前使用 FL2VA 基座与 Pika FL2VA LoRA，A/B 测试用的官方 Ref2VA 基座与 Pika Ref2VA LoRA 已从 GPU 实例移除；后续若要支持多张产品参考图（R2V）可在网关扩展，不影响当前 H3。
- 产品旁白建议静音 + 影策 TTS/BGM；H3 原生音频为伴随音效/人声，不等同专业配音。

## 接口

见 `docs/interface.md`；网关部署与约束说明在项目本机 `infra/h3-gateway/README.md`（不推公开仓库）。
