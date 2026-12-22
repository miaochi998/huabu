# huabu-h3-video 接口字段

## 协议身份

- 插件 ID：`huabu-h3-video`
- Provider ID：`huabu-h3-video`
- Base URL：`https://yingce.bonnei.com/h3-gateway`
- 鉴权：`Authorization: <H3 网关令牌>`（后台渠道 API Key 填写网关令牌）
- 创建：`POST /api/v1/comfyui/comfyui_workflow/fasth3_0921`
- 查询：`GET /api/v1/comfyui/comfyui_workflow/result/{task_id}`

## 创建请求（JSON）

| 字段 | 类型 | 说明 |
|---|---|---|
| `prompt` | string | 必填，1–12000 字符 |
| `duration` | integer | 4–8 秒，默认 5 |
| `resolution` | string | 仅 `960p`（16:9 横屏，成片 1728×960） |

不支持参考图、首尾帧或参考音频；对应输入会被网关拒绝。

## 创建响应

```json
{"code":"Success","data":{"task_id":"<uuid>","status":"pending","message":"已加入队列"},"msg":""}
```

## 查询响应

- 进行中：`data.status` 为 `pending` / `processing`；
- 成功：`data.status = "succeeded"`，`data.results = [{"type":"video","url":"https://yingce.bonnei.com/h3-gateway/api/v1/results/<task_id>?key=<随机key>"}]`，并附带 `width/height/video_seconds/elapsed_seconds`；
- 失败：`data.status = "failed"`，`data.message` 为错误原因；
- `code` 非 `Success`（如 `BadRequest` / `Unauthorized` / `InvalidWorkflow` / `NotFound`）时，影策按错误处理，`msg` 为错误说明。

成片 URL 使用随机 key 保护、有时效风险，影策宿主会立即下载并持久化到资产。

<!-- YINGCE_MANIFEST_CONTRACT_START -->
## Manifest 完整接口定义

以下 JSON 与插件包内实际 `manifest.json` 逐字段一致，覆盖插件身份、权限、配置、鉴权、参数、校验、创建、Agent、查询、取消、结果下载、响应和 Agent 响应映射。`documentation` 字段的值就是当前完整文档；为避免文档在自身内部无限递归，JSON 中仅用等义占位文本表示正文。

```json
{
  "apiVersion": "yingce.plugin/v2",
  "id": "huabu-h3-video",
  "name": "自建 H3 GPU 视频",
  "version": "1.0.0",
  "author": "huabu",
  "description": "通过自建 H3 网关调用 AutoDL RTX 5090 上的 FastH3 文生视频工作流。",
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
            "description": "输出分辨率标签，当前仅支持 960p（16:9 横屏，最终 1728×960）。"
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
        }
      }
    ],
    "workflows": [
      {
        "id": "fasth3_0921",
        "label": "FastH3 文生视频 0921（自建 5090）",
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
              "960p"
            ],
            "description": "16:9 横屏，最终成片 1728×960"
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
