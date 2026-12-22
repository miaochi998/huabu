# huabu H3 自建 GPU 视频

该插件把影策统一视频请求转换为 `huabu-h3-video` 自建网关的异步视频任务，网关再调用 AutoDL RTX 5090 实例上的 ComfyUI：

- **文生视频**：FastH3 0921（双采样）；
- **首帧图生视频**：FastH3 首帧参考视频 0930（以传入的首帧图片作为首帧/参考，最多 1 张图片）；
- 画幅：文生支持 **16:9 / 9:16**；首帧图生视频**跟随首帧图片的宽高比**（竖屏关键帧 → 竖屏成片）；
- 清晰度档：**720p / 960p**（首采样 megapixels 0.25 / 0.4，再 ×2 输出；实际像素按 32 对齐，例如 9:16 720p 约 768×1344，16:9 720p 约 1344×768，960p 为约 960×1728 / 1728×960）；
- 时长：**4–8 秒**（整数，默认 5 秒）；输出 24fps、带 32kHz 立体声；
- 单卡串行排队，实测约 108–140 秒/条（视清晰度与首帧模式）；网关地址指向测试站 `https://yingce.bonnei.com/h3-gateway`；
- 鉴权：后台渠道的 API Key 填自建 H3 网关令牌（不是 AutoDL Token）；首帧图片由影策自动发布为带签名的公网 URL（`requiresPublicMediaUrls=true`）。

## 测试站模型能力配置

- 操作（operations）：`text_to_video`、`image_to_video`；默认 `text_to_video`；
- 时长：range 4–8，默认 5；比例：`16:9`、`9:16`，默认 `16:9`（首帧图生跟随首帧）；
- 分辨率：`720p`、`960p`，默认 `960p`；
- 参考图：`maxImages=1`（`minImages=0`）；不支持视频/音频参考、尾帧、多参考图；
- 模型 ID / 上游模型 ID：`fasth3_0921`；协议：`huabu-h3-video`。

## 接口

见 `docs/interface.md`。网关部署与约束说明在项目本机 `infra/h3-gateway/README.md`。
