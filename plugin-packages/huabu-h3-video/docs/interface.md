# huabu-h3-video 接口字段（v1.2.0 · Pika Flex 6 步）

## 协议身份

- 插件 ID：`huabu-h3-video`；Provider ID：`huabu-h3-video`
- Base URL：`https://yingce.bonnei.com/h3-gateway`
- 鉴权：`Authorization: <H3 网关令牌>`（测试站渠道 API Key 填网关令牌）
- 创建：`POST /api/v1/comfyui/comfyui_workflow/fasth3_0921`（保持原工作流 ID / 模型 ID 兼容）
- 查询：`GET /api/v1/comfyui/comfyui_workflow/result/{task_id}`

## 创建请求（JSON）

| 字段 | 类型 | 说明 |
|---|---|---|
| `prompt` | string | 必填，1–12000 字符 |
| `duration` | integer | 4–8 秒，默认 5；帧数按 H3 17k+5 网格取整（5 秒→124 帧） |
| `resolution` | string | 兼容字段：`720p` 或 `960p`（含旧别名）；**两者均输出 H3 原生 768p（约 0.98MP）** |
| `ratio` | string | `16:9` → 1344×768；`9:16` → 768×1344；默认 `16:9` |
| `first_frame` | string | 可选，公网可达的 http(s) 首帧图片 URL；**提供则走首帧图生视频（FL2VA first_frame），省略则走文生视频（T2V）** |

- 插件 create 请求体映射：`prompt←request.prompt`、`duration←request.duration`、`resolution←lower(request.resolution)`、`ratio←request.aspectRatio`、`first_frame←request.images[role=first_frame].value`（回退第一张图，`$omitEmpty`）。
- 本插件能力配置只开放文生视频与单张首帧图生视频；不支持尾帧、多参考图、参考视频/音频（网关会拒绝这些字段）。

## 网关后端实现（Pika H3 Flex 6 步）

- 模型：官方 `minimax_h3_fl2va_pruned_int8_convrot.safetensors`（20.97GB，pruned INT8）作为 FL2VA 基座，叠加载 `pika_h3_flex_fl2va_v1_bf16.safetensors`（1.96GB，ComfyUI `LoraLoaderModelOnly`，strength 1.0）。
- 共用：`qwen3vl_32b_minimax_h3_nvfp4_awq.safetensors` 文本编码器、`minimax_h3_video_vae_fp16.safetensors` 视频 VAE、`minimax_h3_audio_vae_fp32.safetensors` 音频 VAE。
- 采样：`KSamplerSelect lcm` + `ManualSigmas("1.0, 0.972973, 0.923077, 0.8, 0.571429, 0.333333, 0.0")`、CFG 1.0；`MiniMaxH3ImageToVideo` 的 `width/height` 直接设为 1344×768 或 768×1344，`length` 为 17k+5 帧数；不叠加 Turbo/Lightning。
- 文生（无 first_frame）：`pika_h3_t2v_prompt.json`（16 节点 API prompt，无 LoadImage）。
- 首帧图生（有 first_frame）：`pika_h3_i2v_prompt.json`（17 节点 API prompt，LoadImage 节点 148 接 `MiniMaxH3ImageToVideo.first_frame`）；网关先下载首帧 → `POST /upload/image` 到 ComfyUI input → 填节点 148 `image`。
- 两条工作流最终都取 SaveVideo 节点 `92` 的成片（`video/huabu_h3_pika_t2v_*` / `video/huabu_h3_pika_i2v_*`）。
- 旧 FastH3 模板文件仍保留在网关目录作回滚参考，但新任务不再使用。

## 响应

创建：`{"code":"Success","data":{"task_id":"<uuid>","status":"pending","message":"已加入队列"},"msg":""}`

查询：

- `data.status` = `pending` / `processing` / `succeeded` / `failed`；
- 成功：`data.results = [{"type":"video","url":"https://yingce.bonnei.com/h3-gateway/api/v1/results/<task_id>?key=<随机key>"}]`，附带 `width/height/video_seconds/elapsed_seconds`；
- 失败：`data.message` 为错误原因（如首帧下载/上传失败、ComfyUI 执行失败、超时）；
- 成片落盘在网关 `results/`，影策宿主收到后立即下载并持久化到资产。

<!-- YINGCE_MANIFEST_CONTRACT_START -->
## Manifest 完整接口定义

以下 JSON 与插件包内实际 `manifest.json` 逐字段一致，覆盖插件身份、权限、配置、鉴权、参数、校验、创建、Agent、查询、取消、结果下载、响应和 Agent 响应映射。`documentation` 字段的值就是当前完整文档；为避免文档在自身内部无限递归，JSON 中仅用等义占位文本表示正文。

```json
{
  "apiVersion": "yingce.plugin/v2",
  "id": "huabu-h3-video",
  "name": "自建 H3 GPU 视频",
  "version": "1.2.0",
  "author": "huabu",
  "description": "通过自建 H3 网关调用 AutoDL RTX 5090 上的 H3 · Pika Flex 6 步：支持文生视频与首帧图生视频（16:9/9:16，原生 768p（1344×768 / 768×1344），4–8 秒，带立体声）。",
  "permissions": [
    "generation.run",
    "media.read"
  ],
  "configuration": {
    "fields": [
      {
        "name": "apiKey",
        "type": "secret",
        "label": "H3 网关令牌",
        "required": true,
        "description": "填写自建 H3 网关部署时生成的访问令牌，不是 AutoDL Token。"
      }
    ]
  },
  "contributes": {
    "providers": [
      {
        "id": "huabu-h3-video",
        "label": "自建 H3 GPU 视频",
        "capabilities": [
          "video"
        ],
        "scopes": [
          "admin.system-channel",
          "user.custom-channel",
          "canvas",
          "creation"
        ],
        "baseUrl": "https://yingce.bonnei.com/h3-gateway",
        "auth": {
          "type": "header",
          "field": "apiKey",
          "header": "Authorization"
        },
        "parameters": [
          {
            "name": "prompt",
            "type": "string",
            "required": true,
            "mapping": "prompt",
            "description": "视频提示词。"
          },
          {
            "name": "duration",
            "type": "integer",
            "mapping": "duration",
            "description": "视频时长（秒），4–8 秒，默认 5 秒。"
          },
          {
            "name": "resolution",
            "type": "string",
            "mapping": "resolution",
            "description": "兼容影策既有选项：720p/960p 均映射到 H3 原生 0.98MP（16:9→1344×768，9:16→768×1344），以获得最佳文字与结构保真。"
          },
          {
            "name": "images",
            "type": "media[]",
            "mapping": "first_frame",
            "description": "首帧图片（image_to_video 时 1 张，来自已上传资源，影策自动发布公网地址）。纯文生视频时不要传图片。"
          }
        ],
        "create": {
          "method": "POST",
          "path": "/api/v1/comfyui/comfyui_workflow/{{model}}",
          "contentType": "application/json",
          "body": {
            "prompt": {
              "$ref": "request.prompt"
            },
            "duration": {
              "$ref": "request.duration"
            },
            "resolution": {
              "$omitEmpty": {
                "$lower": {
                  "$ref": "request.resolution"
                }
              }
            },
            "ratio": {
              "$omitEmpty": {
                "$ref": "request.aspectRatio"
              }
            },
            "first_frame": {
              "$omitEmpty": {
                "$coalesce": [
                  {
                    "$first": {
                      "$map": {
                        "from": {
                          "$filter": {
                            "from": {
                              "$sortByOrder": {
                                "$ref": "request.images"
                              }
                            },
                            "as": "media",
                            "where": {
                              "$eq": [
                                {
                                  "$ref": "media.role"
                                },
                                "first_frame"
                              ]
                            }
                          }
                        },
                        "as": "media",
                        "in": {
                          "$ref": "media.value"
                        }
                      }
                    }
                  },
                  {
                    "$first": {
                      "$map": {
                        "from": {
                          "$sortByOrder": {
                            "$ref": "request.images"
                          }
                        },
                        "as": "media",
                        "in": {
                          "$ref": "media.value"
                        }
                      }
                    }
                  }
                ]
              }
            }
          }
        },
        "poll": {
          "method": "GET",
          "path": "/api/v1/comfyui/comfyui_workflow/result/{{taskId}}"
        },
        "response": {
          "taskIdPaths": [
            "data.task_id"
          ],
          "statusPaths": [
            "data.status"
          ],
          "errorPaths": [
            "code"
          ],
          "messagePaths": [
            "data.message",
            "msg"
          ],
          "resultPaths": [
            "data.results"
          ],
          "resultKind": "video",
          "resultEphemeral": true
        },
        "requiresPublicMediaUrls": true
      }
    ],
    "workflows": [
      {
        "id": "fasth3_0921",
        "label": "H3 · Pika Flex 6步（自建 5090）",
        "providerId": "huabu-h3-video",
        "capability": "video",
        "parameters": [
          {
            "name": "prompt",
            "type": "string",
            "required": true,
            "mapping": "prompt"
          },
          {
            "name": "duration",
            "type": "integer",
            "mapping": "duration",
            "description": "视频时长 4–8 秒，默认 5 秒"
          },
          {
            "name": "resolution",
            "type": "string",
            "mapping": "resolution",
            "values": [
              "720p",
              "960p"
            ],
            "description": "720p/960p 均映射 H3 原生 768p；16:9/9:16 由画幅比例决定输出 1344×768 或 768×1344"
          }
        ],
        "defaults": {
          "duration": 5,
          "resolution": "960p"
        }
      }
    ]
  },
  "documentation": "<当前插件的完整 documentation，由 README.md 与 docs/interface.md 拼接而成；为避免 JSON 递归，此处不重复展开正文。>"
}
```
<!-- YINGCE_MANIFEST_CONTRACT_END -->
