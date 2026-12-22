# huabu-h3-video 接口字段（v1.1.0）

## 协议身份

- 插件 ID：`huabu-h3-video`；Provider ID：`huabu-h3-video`
- Base URL：`https://yingce.bonnei.com/h3-gateway`
- 鉴权：`Authorization: <H3 网关令牌>`（后台渠道 API Key 填网关令牌）
- 创建：`POST /api/v1/comfyui/comfyui_workflow/fasth3_0921`
- 查询：`GET /api/v1/comfyui/comfyui_workflow/result/{task_id}`

## 创建请求（JSON）

| 字段 | 类型 | 说明 |
|---|---|---|
| `prompt` | string | 必填，1–12000 字符 |
| `duration` | integer | 4–8 秒，默认 5 |
| `resolution` | string | `720p` 或 `960p`（首采样 megapixels 0.25 / 0.4，随后 ×2） |
| `ratio` | string | `16:9` 或 `9:16`；仅文生视频使用；首帧图生视频跟随首帧图片宽高比 |
| `first_frame` | string | 可选，公网可达的 http(s) 首帧图片 URL；传了就走首帧图生视频工作流 |

- `first_frame` 来自影策 `request.images` 中 role=`first_frame` 的图片（单张图 image_to_video 时由宿主自动标注；也回退取第一张图片）。影策对声明了 `requiresPublicMediaUrls=true` 的协议会自动生成对象存储签名 URL。
- 不支持尾帧、多张参考图、参考视频/音频；对应输入会被网关拒绝。
- 插件 create 请求体映射：`prompt←request.prompt`、`duration←request.duration`、`resolution←lower(request.resolution)`、`ratio←request.aspectRatio`、`first_frame←request.images[role=first_frame].value`（回退第一张图，`$omitEmpty`）。

## 网关工作流选择与参数映射

| 场景 | 模板 | 关键改动 |
|---|---|---|
| 无 first_frame（文生） | `fasth3_prompt.json`（54 节点 UI 图 → 34 节点 API prompt） | 节点 352 prompt；265 秒数；350 ResolutionSelector：`aspect_ratio` = 16:9 (Widescreen) 或 9:16 (Portrait Widescreen)，`megapixels`=0.25（720p）或 0.4（960p），`multiple=32` |
| 有 first_frame（首帧图生） | `fasth3_first_frame_prompt.json`（66 节点 UI 图 → 43 节点 API prompt，FastH3 首帧参考视频-双采样 0930） | 节点 352 prompt；265 秒数；357 LoadImage 图片名（网关先下载首帧→`POST /upload/image` 到 ComfyUI input）；370 ImageScaleToTotalPixels `megapixels`=0.25/0.4（节点 376=true 时 374/375 宽高跟随首帧）；358 参考图编码缩放保持 1MP |

两条工作流最终都取节点 `284`（`video/Multi-shot_FastH3_*.mp4`，第二次采样成片）作为结果；节点 98 为预览。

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
  "version": "1.1.0",
  "author": "huabu",
  "description": "通过自建 H3 网关调用 AutoDL RTX 5090 上的 FastH3 0921：支持文生视频与首帧图生视频（16:9/9:16，720p/960p 档，4–8 秒）。",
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
            "description": "输出分辨率标签：720p 或 960p。文生视频时配合画幅比例决定横/竖屏；首帧图生视频时按首帧比例决定画幅，档位控制目标清晰度。"
          },
          {
            "name": "images",
            "type": "media[]",
            "mapping": "first_frame",
            "description": "首帧图片（image_to_video 时最多 1 张，必须来自已上传资源，影策会自动发布公网地址）。纯文生视频时不要传图片。"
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
        "label": "FastH3 0921 文生/首帧生视频（自建 5090）",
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
            "description": "720p 或 960p 档；文生支持 16:9/9:16，首帧图生按首帧比例决定画幅"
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
