# huabu H3 自建 GPU 视频

该插件把影策统一视频请求转换为 `huabu-h3-video` 自建网关的异步文生视频任务，网关再调用 AutoDL RTX 5090 实例上的 ComfyUI（FastH3 0921 工作流）。

- 仅支持**文生视频**，16:9 横屏，最终成片 **1728×960 / 24fps / 带 32kHz 立体声**；
- 时长 **4–8 秒**（整数，默认 5 秒）；
- 单卡串行排队，实测约 108–113 秒/条；网关地址在插件清单中指向测试站 `https://yingce.bonnei.com/h3-gateway`；
- 鉴权：后台渠道的 API Key 填写自建 H3 网关令牌（由部署时生成），不是 AutoDL Token。

## 配置

1. 后台「渠道与模型」新增渠道，协议选择本插件 `huabu-h3-video`，Base URL / API Key 按插件配置填写；
2. 新增模型：模型 ID / 上游模型 ID 均填 `fasth3_0921`，能力为视频，协议 `huabu-h3-video`；
3. 模型能力参数：时长 4–8 默认 5；比例 16:9；分辨率 `960p`；模式 `text_to_video`；参考图/视频/音频上限为 0；
4. 开启渠道与模型后在视频节点使用。

## 接口

见 `docs/interface.md`。网关部署与约束说明在项目本机 `infra/h3-gateway/README.md`。
