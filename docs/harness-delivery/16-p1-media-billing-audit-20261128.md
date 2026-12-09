# P1-0 媒体计量只读审计（2026-11-28）

**性质**：只读审计，不改代码、不改数据库、不创建 P1 开发分支。\
**生产基线**：`harness-api-20261127-7868b83`，A3 `catalog_version=v12`。\
**审计范围**：media 池 76 个条目（video 49 + plan 17 + image 10）；按唯一模型 ID 去重后同为 76 个。\
**数据来源**：生产只读 `billing_setting.billing_expr` / `ModelPrice` / `ModelRatio` / `abilities` / `channels` / `harness_settlements` / `harness_ledger_events`，本地代码与生产日志；未对 76 个模型逐个付费调用。\
**P1-A 状态**：2026-11-28 冻结；A1 已合并 `c6ae2a125`；P1-A 最终研发收口镜像 `harness-api-20261130-975c7f5` 之后，P0-2、PR #3、v1.25 增量维护、参考秒修复镜像 `harness-api-20261203-14cc1e3` 与 GW-001～GW-009 整改镜像 `harness-api-20261209-8f3223f` 已部署（P1-A2 媒体账本白名单已补齐逻辑入口；GW 整改详见 §10.21）；研发收口完成，A2 仍待 Harness 联合验收。冻结基线、wire 契约与验收矩阵见 §10。

## 1. 结论

1. New API 的**内部计价能力已经存在**：图片张数、视频秒数、按次固定价、阶梯表达式、结算金额都能算。
2. 缺口在**计量事实到 B1/B3 的传递**：当前 49 个 video + 17 个 plan 的 B1 都是 `usage_unit=token`、token 字段 `null`、`split_known=false`、`usage_source=unavailable`；B3 只有 `billing_basis=token` + 金额，没有 quantity/components。图片 B1 不同：GPT Image 有上游 token 数据、Nano Banana 有估算/上游 token 数据，但都没有 `image_count`；B3 同样没有 image quantity。总述不能把图片说成 token 全空。
3. 不是所有模型都能直接复用：视频 49 个条目中，14 个 A 型（实际秒可用，只缺 B1/B3），19 个 B 型（实际输出 + 估算参考混用），8 个 C 型（完成实测被结算跳过），8 个 D 型（上游完成秒缺失/不确定）。Plan 17 个是 per_call 固定表达式，主要缺 B3 的 `per_call` + quantity。
4. 图片 10 个：GPT Image 4 个内部已按实际 `data[]` 数量调整 ModelPrice（A+C）；Nano Banana 6 个当前固定 1 张/请求，`candidateCount` 未进入计价（C+D，若未来上游支持多图则升级 B+C）。
5. **P0.1 已热修**：Plan 池的 `seedance2.5-flash-480p-once-2` / `-720p-once-2` 在 A3 和渠道 69 中存在，但 `supplyvideo` 插件原先只声明 `-once-1`；生产真实调用返回 400 `invalid_api_platform`。已补插件声明（提交 `ae5b00b6d`，镜像 `harness-api-20261128-ae5b00b` 已部署），生产零费用校验已通过；尚未跑 $0.85/$1.20 的真实生成完成结算。
6. 媒体账本扩展必须 additive：历史行保持 token；B1 新增 `media_usage`，B3 新增 `billing_quantity`/`billing_components`；顶层 `billing_basis` 的新枚举必须提前通知 Harness，`mixed` 不能单方面启用。

## 2. 分级口径

本报告使用多标签，不互斥：

- **A 直接复用**：内部已有完整事实/金额，只缺 B1/B3 暴露。
- **B 补充适配**：上游有数据或已有 completion facts，但内部没有正确使用/结算。
- **C 契约扩展**：内部金额已算出，B1/B3 缺对应商业表达。
- **D 能力受限**：上游本身不提供所需数据，或当前不支持多图/多秒。
- **E 计价口径待确认**：请求估算、实测、按次、参考秒等口径未冻结。

## 3. 图片模型能力表（10）

| 模型 | 协议 | 请求数量 | 实际数量来源 | 内部最终计费用实际数 | 当前 B1 | 当前 B3 | 标签 | 证据 |
|---|---|---|---|---|---|---|---|---|
| `gpt-image-2.5-flare` / `-2.5-sunburst` / `-2.6-flare` / `-2.6-sunburst` | OpenAI Images 同步 | `n`，转换/覆盖后的出站 n | 非流式 `data[]` 中带非空 `url`/`b64_json` 的条目数；SSE 按 completed 事件数 | 正常完成时是：`UpdateImageCount` 写回 `otherRatios["n"]`，ModelPrice 按实际张数结算；空/解析失败/中断回退请求 n | `usage_unit=token`，token 字段为上游 token/估算；无 `image_count` | `billing_basis=token` + 金额；无 `image_count`/quantity | **A+C**；`n>1` 当前上游 400（多图能力 D，不影响 n=1） | `relay/channel/openai/relay_image.go`、`relay/image_handler.go`、`relay/common/relay_info.go`、`service/text_quota.go` |
| `Nano Banana 2.1 1K/2K/4K`、`Nano Banana Pro 1K/2K/4K` | Gemini 原生同步 `generateContent` | `candidateCount` 透传；当前计费未读取 | `candidates[].parts[].inlineData` 计数；实际调用 `candidateCount=2` 只返回 1 个 candidate/1 张图 | 否：固定 ModelPrice 每次请求 1 份；parts 数量不影响 quota | `usage_unit=token`；Nano Banana B1 常为估算 token；无 `image_count` | `billing_basis=token` + 固定金额；无 `image_count`/quantity | **C+D**（当前多图能力未证实；若上游支持多图则升级 B+C） | `relay/channel/gemini/*`、`relaykit/dto/gemini.go`、`service/text_quota.go` |

### 3.1 图片实测结论

- **GPT Image**：生产历史 B1/B3 只有 token + 金额，例如 `gpt-image-2.6-flare` B1 `89/7028/7117` tokens、B3 `0.018`；consume log 有 “Image count 1”，但 `other` 无结构化 `image_count`。真实 `n=2` 调用返回 **400 `n must be 1; multiple images per request are not supported by the upstream image_generation tool yet`**，quota 0，无 settlement。当前上游 GPT Image 只能按单张调用。
- **Nano Banana**：真实 `candidateCount=2` 调用返回 HTTP 200，但 `candidates=1`、`inlineData` 1 张，结算 `0.009`、B1 token `13/1024/1037`；没有 `image_count`。当前应视为单图模型，不能对外承诺一次多张。

## 4. 视频池 49 模型计费事实表

所有 49 个当前 B1 都是 `usage_unit=token` / token 字段 null / `split_known=false` / `usage_source=unavailable`；B3 都是 `billing_basis=token` + 金额。下表省略重复的 B1/B3 形状。

| 组 | 模型 | 表达式/价格 | 计价单位 | 请求事实 | 完成事实/来源 | 内部用实际 | 标签 |
|---|---|---|---|---|---|---|---|
| A | `grok-video1.5-720p-second`；`happyhorse1.1-720p/1080p/720p-edit-second`；`wan3.0-video-480p/720p/1080p`、`wan3.0-video-prime-480p/720p/1080p`；`kling4-720p/1080p-second-no-video`、`kling4-720p/1080p-second-with-video`（共 14） | `output_seconds * rate`；kling with-video 使用 input/output 三元式 | video_second | 提交 facts 为 0/0 | 上游 `usage.output_seconds`/`input_seconds`；实测量 | 是 | **A+C**；kling input 缺失时保持 0，可能少计 input_longer 档 |
| B | `seedance2-1080p-second-1/-2`、`seedance2-480p-second-1/-3`、`seedance2-4k-second`、`seedance2-720p-second-1`、`seedance2-fast-480p-second-1`、`seedance2-fast-720p-second-1`、`seedance2-mini-480p-second`、`seedance2-mini-720p-second`、`seedance2.5-1080p-second-1`、`seedance2.5-480p-second-1/-3`、`seedance2.5-720p-second-1`（14）；`wan3-1080p-second`、`wan3-480p-second-1/-2`、`wan3-720p-second-1/-2`（5） | `(reference_seconds>0 ? ceil(seconds+reference_seconds) : seconds) * rate` | video_second | `seconds`、`reference_seconds`（参考视频时请求秒数）、`output_seconds`、`input_seconds` 均为请求估算 | 完成 `output_seconds` 实测；`reference_seconds` 无实测时保留请求估算 | 输出实测，参考混用 | **B+C+E**：需把实测输出/估算参考拆开标源 |
| C | `seedance2-480p-second-2`、`seedance2-720p-second-2`、`seedance2-fast-480p-second-2`、`seedance2-fast-720p-second-2`、`seedance2.5-480p-second-2`、`seedance2.5-480p-second-4`、`seedance2.5-720p-second-2`、`seedance2.5-720p-second-3`（8） | 无 expr；`ModelPrice p × seconds`（隐式倍率） | video_second（隐式） | 只返回请求 `seconds` | 完成 facts 会提取，但 `PerCallBilling` 跳过结算 | 否：冻结请求秒数，忽略完成实测 | **B+C+E**：内部对实际输出不重算；带参考视频时可能少收参考秒 |
| D1 | `MiniMax-H3-Max-480p`、`-480p-first-last-frame`（0.012/s）；`-768p`、`-768p-first-last-frame`（0.024/s）；`muse-video-720p`（0.012/s） | `u("seconds") * rate` | video_second | `{seconds:请求值}` | 完成 `usage.seconds` 有则实测，无则 state/请求估算；真实 MiniMax 5s 完成响应无 usage | 有 usage 时实际，否则估算 | **C+D+E**：上游常无 usage；真实任务按请求 5s 结算，B1 应标 unavailable，B3 应 quantity 5 estimated |
| D2 | `seedance2.5-flash-480p-second-1`、`-720p-second-1`、`-720p-second-2`（3） | 分别 `0.09/0.05`、`0.13/0.065`、`0.06` | video_second | 四事实估算 | 上游通常不报 output/input 秒；有 `usage.seconds` 才更新 | 参考/输出可能估算 | **C+D+E**：Flash 上游无实测秒，只能估算 |
| 合计 | 49 | | | | | | A=14，B=19，C=8，D=8 |

> 2026-12-03 修复：B 组及 D2 中走 `supplyvideo` 的按秒参考模型，参考秒已改为
> 提交前服务端真实量测，不再以请求 `seconds` 估算；量测失败直接 400 且不建任务。
> 本表其余历史审计结论保留，修复与实测见 §10.20。

### 4.1 生产实测补充

- `MiniMax-H3-Max-480p` 真实 5s 任务：提交 200，任务 `SUCCESS`，quota 30000，settlement `0.06`；内部 `billing_context.tiered_snapshot.usage_facts={"seconds":5}`，日志 `usage_facts={"seconds":5}`；上游 `data` 无 `usage`。B1 仍是 token/unavailable。→ **内部按请求 5s 结算，B1 无法说明这是估算，B3 无法说明 5s 来源**。
- `seedance2-mini-480p-second` 生产事件：B1 token/0/unavailable，B3 token 0.16；表达式 4s×0.04。→ **内部金额对，账本数量缺**。
- `seedance2-fast-720p-once-1` 生产事件：B1 token/0/unavailable，B3 token 0.52；Plan per_call。→ **B3 应 per_call + quantity 1**。
- **TA 14 个 A 型高风险**：插件提交事实故意写 `{output_seconds:0,input_seconds:0}`；如果完成响应没有 `usage`，完成 facts 为空，表达式按 0 求值，内部可能结算 0/退款，而不是按请求秒估算。这是比“只缺 B1/B3”更严重的无数据兜底缺口，P1-A 必须先冻结该族合同口径（请求估算 vs 0/退款）。
- **Token fallback 风险**：`extractUsageOnComplete` 在秒事实缺失但响应带 `usage.total_tokens` 时会回退返回 `{tokens,totalTokens}`；此时 B1 可能变成 `usage_source=upstream` 并带 Token 总量，而表达式仍按秒估算/按零结算，B1 与 B3 语义错位。

## 5. Plan 17 模型

17 个全部是 `tier("per_video", 常量)` 固定表达式，内部按次金额正确；当前 B1 仍 token/unavailable，B3 token + 固定金额。

| 组 | 模型 | 表达式 | 内部 | 标签 |
|---|---|---|---|---|
| PAI 按次 | `seedance2-720p-once-1/-2/-3`、`seedance2-fast-720p-once-1/-3/-4`、`seedance2.5-720p-once`、`seedance2.5-flash-480p-once-2`、`seedance2.5-flash-720p-once-2`（9）；`wan3-1080p-once`、`wan3-720p-once`（2） | `tier("per_video", 0.40–1.20)` | 固定金额正确 | **A+C**；`-once-2` 两个模型存在插件断链（见 5.1） |
| video-line 按次 | `gemini-omni-1.1-flash-1080p-10s`、`-1080p-10s-first-last-frame`、`-720p-10s`、`-720p-10s-first-last-frame`、`gemini-omni-1.2-flash-720p-10s`、`gemini-omni-1.2-flash-720p-15s` | `tier("per_video", 0.102–0.24)` | 固定金额正确 | **A+C** |

### 5.1 生产阻断：2 个 Plan 模型在插件中不存在

- 生产 A3/plan 与渠道 69 有 `seedance2.5-flash-480p-once-2`、`seedance2.5-flash-720p-once-2`。
- `plugins/tasks/supplyvideo/plugin.js` 只声明 `-once-1`；`isKnownModel`/`modelProfile` 对 `-once-2` 不支持。
- 生产真实调用 `seedance2.5-flash-480p-once-2` 返回 **400 `invalid_api_platform`**，未创建任务、无费用。
- 这不是 P1 账本问题，而是 **当前 A3/插件目录漂移的 P0.1 阻断项**。已补 `-once-2` 两个模型（提交 `ae5b00b6d`，镜像 `harness-api-20261128-ae5b00b`）；生产用缺 prompt 的零费用请求验证，两个模型均返回插件校验 `field prompt is required`，不再是 `invalid_api_platform`。实际付费生成/完成结算未跑，避免 $0.85/$1.20 成本；本地 `TestSupplyVideoDecodeRequest` 已覆盖 `-once-2` 解码与 per-call facts。
- 旧 `-once-1` 与其他插件历史模型未批量删除：插件支持范围与当前生产启用范围不必完全一致，避免影响历史任务和已部署实例。后续可加“A3 目录 ⊆ 插件支持”的部署前检查，而不是靠删模型对齐。
- 同批目录漂移还包括：`billing_expr` 里仍有 4 个未进入任何 video 池的 `SECOND_MODELS`（`grok-video1.5-480p-second`、`minimax-h3-max-480p/768p/1080p-second`）；插件 `models` 声明也多于生产 abilities。P0.1 应一并清理或明确标记历史。

## 6. B1/B3 账本缺口

### 6.1 当前真实 B1

```json
{
  "event_id": "ue_...",
  "event_type": "usage",
  "request_id": "9e71f659-...",
  "gateway_request_id": "202611270807...",
  "run_id": "9e71f659-...",
  "usage_unit": "token",
  "usage": {
    "input_tokens": null,
    "output_tokens": null,
    "cache_read_tokens": null,
    "cache_write_tokens": null,
    "split_known": false
  },
  "usage_source": "unavailable",
  "is_estimated": false,
  "observed_at": "2026-11-27T08:07:10.046Z",
  "record_version": 1,
  "supersedes_event_id": null
}
```

### 6.2 当前真实 B3

```json
{
  "event_id": "ce_...",
  "event_type": "status_change",
  "cost_id": "cost_202611270807...",
  "request_id": "9e71f659-...",
  "gateway_request_id": "202611270807...",
  "status": "settled",
  "currency": "USD",
  "billing": {
    "base_amount": "0.16",
    "group_ratio": 1,
    "tax_rate_percent": 0,
    "total_amount": "0.16"
  },
  "billing_basis": "token",
  "procurement_price_version": "pw-...",
  "record_version": 1,
  "supersedes_event_id": null,
  "observed_at": "2026-11-27T08:07:10.125Z"
}
```

### 6.3 缺口表

| 代表 | 内部真实事实 | 当前 B1 | 当前 B3 | 应补 |
|---|---|---|---|---|
| `seedance2-mini-480p-second` | 表达式 4s×0.04，settlement 0.16 | token/0/unavailable | token/0.16 | B1 `media_usage.video.output_seconds=4`（upstream）或 unavailable；B3 `billing_basis=video_second`、quantity 4、source |
| `MiniMax-H3-Max-480p-first-last-frame` | 内部 usage_facts seconds=5，settle 0.06；上游 data 无 usage | token/0/unavailable | token/0.06 | B1 video unavailable/null；B3 video_second quantity 5 source estimated |
| `wan3-480p-second-1` | 表达式 4s×0.04，settle 0.16 | token/0/unavailable | token/0.16 | 同 A 型 |
| `seedance2-fast-720p-once-1` | per_video 0.52 | token/0/unavailable | token/0.52 | B3 per_call quantity 1 source request |
| `gpt-image-2.6-flare` | ModelPrice 0.018×1，B1 token 89/7028/7117 | token/token | token/0.018 | B1 media_usage.images count 1 source observed；B3 image quantity 1 |
| `Nano Banana 2.1 1K` | ModelPrice 0.009×1，B1 token 13/1024/1037 | token/token | token/0.009 | B1 image count 1 observed；B3 image quantity 1 |

### 6.4 根因

- `harnessSettlementCorrelationFromContext` 默认 `UsageUnit: token`；`recordTaskHarnessSettlement` 直接构造 `harnessSettlementCorrelation{UsageUnit: harnessUsageUnitToken}`。
- 任务结算只接收 token total，不接收 seconds/image_count；tiered 完成路径 `RecalculateTaskQuota` 不带 usage 参数。
- B1 事件只复制 token 字段；`harnessUsageDiffers` 不比较 media 字段。
- B3 事件只复制金额；没有 quantity/components。
- DB 表 `HarnessLedgerEvent` 没有 media quantity/components 列，wire DTO 也没有字段。

## 7. 建议的 additive 契约

**B1**（保留原 `usage` 不动）：

```json
{
  "usage": {"input_tokens": 10, "output_tokens": 0, "total_tokens": 10, "split_known": true},
  "media_usage": {
    "images": {"count": 1, "unit": "image", "source": "observed"},
    "video": {"input_seconds": null, "output_seconds": null, "unit": "video_second", "source": "unavailable"}
  }
}
```

- 原 `usage_unit` 保持 `token` 历史语义；媒体维度各自带 `source`。
- `source` 枚举：`upstream`（上游 usage）、`observed`（网关从响应/产物计数或直接观测）、`estimated`（请求参数/规则估算）、`unavailable`（无数据）。
- 实际视频时长归 B1；最终计费时长归 B3，不混用。

**B3**（保留金额权威）：

```json
{
  "billing_basis": "video_second",
  "billing_quantity": "5",
  "billing_quantity_source": "estimated",
  "billing_components": [
    {"basis": "video_second", "quantity": "5", "source": "estimated"},
    {"basis": "reference_video_second", "quantity": "0", "source": "request"}
  ],
  "billing": {"base_amount": "0.06", "total_amount": "0.06"}
}
```

- `billing_basis` 新枚举必须提前给 Harness allowlist；`mixed` 只在双方确认后使用。
- `billing_components` 只承诺 basis/quantity/source 可追溯，不承诺每个组件的金额拆分；金额仍以 `billing.base_amount/total_amount` 为权威。
- Plan：`billing_basis=per_call`、`billing_quantity="1"`、`billing_quantity_source="request"`。
- 历史行保持 `billing_basis=token`，不回填、不改写。

## 8. 实施边界建议

- **P0.1（已完成热修，独立于 P1）**：`supplyvideo` 插件已补 `-once-2` 两个模型（`ae5b00b6d`），镜像 `harness-api-20261128-ae5b00b` 已部署；生产零费用路由校验通过。旧模型不批量删除；建议后续增加 A3 目录与插件支持范围的一致性检查。
- **P1-A（媒体用量与账本扩展）**：B1 `media_usage`、B3 `billing_quantity/components`；图片/视频事实贯通；先做图片和 Plan per_call，再做视频秒。
- **P1-B（异步结算可靠性）**：Pending、not_dispatched、dispatched_unknown、idempotency、未知结果、退款、修正；高风险，单独交付。
- P1-A 与 P1-B 不捆绑；P1 单独报价、单独确认，不并入原 ¥4,000/20 天 P0 范围。

## 9. 本次审计未覆盖与付费调用

- 76 个模型的逐个付费调用（只做了 Nano Banana 单图/双图尝试、GPT Image n=2 拒绝、MiniMax 5s 真实任务；其余用代码/生产历史/表达式矩阵）。
- 本次付费调用成本：MiniMax 5s 结算 `0.06 USD`；Nano Banana 2.1 1K 两次各 `0.009 USD`；GPT Image `n=2` 上游 400，quota 0。合计约 `0.078 USD`。
- PNG/WebP 真实上游样本（P0 已有定向测试；本审计未再调用）。
- 上游合同层面的“按请求秒还是实际输出秒”最终口径；表中 E 类需双方确认。

---

## 10. P1-A 冻结基线（2026-11-28）

> 本节是 P1-A 的最终开发基线。§7 的早期示例（媒体对象共用 `source`、B3 只有 `quantity`）由本节“每条事实独立携带 source”的 facts 数组取代；历史审计结论不回改，以本节为执行口径。B3 字段属于 A2 实现，本节只是 wire 草案；A1 只交付 B1。

### 10.1 内部 Facts Schema

内部事实只描述现实，不包含计费结果。`billing_quantity` / `billing_components` 是结算派生层，不能写回 facts。

```json
{
  "version": 1,
  "facts": [
    {
      "name": "requested_seconds",
      "dimension": "video",
      "quantity": "10",
      "unit": "video_second",
      "source": "request"
    },
    {
      "name": "output_seconds",
      "dimension": "video",
      "quantity": "8.5",
      "unit": "video_second",
      "source": "upstream"
    }
  ]
}
```

来源枚举（每条事实独立）：

| source | 含义 |
|---|---|
| `upstream` | 上游明确返回 |
| `observed` | 网关从响应/产物实际观测 |
| `request` | 请求参数明确提供 |
| `estimated` | 按规则估算 |
| `unavailable` | 无法获取 |

数量规则：

- 内部统一十进制字符串，`decimal` 规范化（`10.0` → `10`，`8.50` → `8.5`）。
- 未知用 `null`，禁止写成 `0`；`source=unavailable` 时 `quantity` 必须为 `null`。
- facts 按 `(dimension, name)` 排序，保证同一事实集合的序列化稳定，供 diff 比较。
- 图片事实：`name=count`、`dimension=image`、`unit=image`、`source=observed`。
- 视频事实：`requested_seconds` / `input_seconds` / `output_seconds` / `reference_seconds`，`unit=video_second`。

### 10.2 单一开关与单笔生命周期

- 开关 key：`HarnessMediaLedgerEnabled`（`common.OptionMap`），默认不存在即关闭。
- 采样点：`genBaseRelayInfo` 创建 `RelayInfo` 时采样一次，覆盖整个请求（含重试与流式）。
- 异步任务：提交时把开关与 facts 写入 `TaskBillingContext.MediaLedger` / `MediaFacts`；完成路径从 task 行读取，跨进程、重启可恢复。
- 同一开关同时控制**事实捕获、B1 diff、wire 输出**。只关 wire 会改变事件条数与 `record_version`，不满足兼容要求。
- 关闭时：B1/B3 JSON、事件条数、`record_version` 与旧版完全一致；成本行不带 `media_usage`；历史行不回填。
- 打开只影响新请求；在途任务按提交时状态执行；A1 与 A2 共用一个生产开关，测试环境同一机制打开。
- Facts 是只增的观测记录：后续 settle 不带 facts 时不得清空已发布的事实；只有非空且变化的事实列表才触发新的 B1 版本。
- A1 的任务事实只覆盖 `/v1/videos`（video/plan）；异步图片任务与音频任务不写入视频事实，避免维度错标。
- 生产默认关闭，A1/A2 验收完成、Harness 契约确认后才统一启用。

### 10.3 B1 wire 契约（A1）

`media_usage` 是 B1 的 additive 字段，仅在 facts 非空时出现；为空时省略，保持旧版 JSON 不变。顶层 `usage_source` 继续只描述 token 维度，媒体来源由每条 fact 自己的 `source` 表达。

字段说明：

- `version`：facts schema 版本，当前为 `1`。
- `facts[]`：每条包含 `name`、`dimension`、`quantity`、`unit`、`source`。
- `quantity`：图片张数为 JSON 整数（如 `1`），视频秒数为十进制字符串（如 `"8.5"`），未知为 `null`。
- `source`：五枚举之一（见 §10.1）。

**示例 1：GPT Image（实际 1 张，token 已有）**

```json
{
  "usage_unit": "token",
  "usage": {"input_tokens": 89, "output_tokens": 7028, "split_known": true},
  "usage_source": "upstream",
  "media_usage": {
    "version": 1,
    "facts": [
      {"name": "count", "dimension": "image", "quantity": 1, "unit": "image", "source": "observed"}
    ]
  }
}
```

**示例 2：视频正常完成（输出实测 8.5s，参考 2s 来自请求）**

```json
{
  "usage_unit": "token",
  "usage": {"input_tokens": null, "output_tokens": null, "split_known": false},
  "usage_source": "unavailable",
  "media_usage": {
    "version": 1,
    "facts": [
      {"name": "output_seconds", "dimension": "video", "quantity": "8.5", "unit": "video_second", "source": "upstream"},
      {"name": "reference_seconds", "dimension": "video", "quantity": "2", "unit": "video_second", "source": "request"},
      {"name": "requested_seconds", "dimension": "video", "quantity": "10", "unit": "video_second", "source": "request"}
    ]
  }
}
```

**示例 3：Plan per_call（请求 5s，完成秒数未知）**

```json
{
  "usage_unit": "token",
  "usage": {"input_tokens": null, "output_tokens": null, "split_known": false},
  "usage_source": "unavailable",
  "media_usage": {
    "version": 1,
    "facts": [
      {"name": "output_seconds", "dimension": "video", "quantity": null, "unit": "video_second", "source": "unavailable"},
      {"name": "requested_seconds", "dimension": "video", "quantity": "5", "unit": "video_second", "source": "request"}
    ]
  }
}
```

**示例 4：TA 无 usage（请求 10s，输出未知；零结算仅识别，不修复）**

```json
{
  "usage_unit": "token",
  "usage": {"input_tokens": null, "output_tokens": null, "split_known": false},
  "usage_source": "unavailable",
  "media_usage": {
    "version": 1,
    "facts": [
      {"name": "output_seconds", "dimension": "video", "quantity": null, "unit": "video_second", "source": "unavailable"},
      {"name": "requested_seconds", "dimension": "video", "quantity": "10", "unit": "video_second", "source": "request"}
    ]
  }
}
```

B3 对应：`status=settled`、`total_amount=0`、不输出 `billing_quantity`。测试固定断言该组合，交付报告标记“已识别、未修复”；不得宣称 TA 零结算风险已解决。

**示例 5：失败退款**

B1 照实记录提交时已知事实（如 `requested_seconds` / `output_seconds=null`）；B3 `status=refunded`、金额 0、不输出 `billing_quantity`，不得用 `per_call` 或估算秒数伪造计费数量。

### 10.4 B3 wire 草案（A2，不随 A1 交付）

保留金额权威：`billing.base_amount` / `billing.total_amount` 不变。新增：

- `billing_basis`：A2 allowlist 草案为 `token`、`image`、`video_second`、`reference_video_second`、`per_call`；`mixed` 仅在 Harness 明确同意后使用。
- `billing_quantity`：十进制字符串，必须能解释金额。
- `billing_quantity_source`：五枚举之一。
- `billing_components[]`：`basis` / `quantity` / `source`；复杂计价拆组件，金额仍以 `billing` 为准。
- `cost_calculation_version`：内部算法版本（DB 已有）。
- `procurement_price_version`：沿用现有字段名，不重命名。
- `billing_expr_hash` / `billing_expr_version`：规则标识；完整表达式只存内部账本，不上 wire。

**示例：PAI C 组（请求 10s、实测 8s、按请求 10s 计费，金额不动）**

```json
{
  "billing_basis": "video_second",
  "billing_quantity": "10",
  "billing_quantity_source": "request",
  "billing_components": [
    {"basis": "video_second", "quantity": "10", "source": "request"}
  ],
  "billing": {"base_amount": "0.40", "total_amount": "0.40"},
  "procurement_price_version": "pw-...",
  "cost_calculation_version": "task_frozen_v1",
  "billing_expr_hash": "...",
  "billing_expr_version": 1
}
```

**示例：Plan per_call**

```json
{
  "billing_basis": "per_call",
  "billing_quantity": "1",
  "billing_quantity_source": "request",
  "billing_components": [
    {"basis": "per_call", "quantity": "1", "source": "request"}
  ]
}
```

**示例：TA 无 usage 的 settled 零金额**

`billing_quantity` 省略或 `null`；不得出现“估算 5 秒 + 金额 0”的矛盾组合。该记录是零结算异常的审计证据，不是修复。

**能力边界**：即使向 Harness 提供完整表达式，离线复算仍需要价格表与求值器。对外只承诺“数量、金额、版本、规则标识可核对”，不承诺“完全独立复算”。完整表达式保留在内部账本（A2 增加 `billing_expr` 列），必要时走受控审计导出，不进 B3 wire。

**历史兼容**：历史行保持 `billing_basis=token`，不回填、不改写。

### 10.5 A1 / A2 范围

| 阶段 | 交付 |
|---|---|
| A1 | 内部 facts 模型、单开关、持久化、GPT Image / Nano Banana 张数、Plan 提交事实、B1 `media_usage`、diff/版本链 |
| A2 | 视频 49 模型事实（TA 14、PAI B 19、PAI C 8、D 组 8）、完成轮询观测、B3 `billing_basis`/quantity/components、表达式快照列、三库完整回归 |

D 组规则：有上游 `usage` 记 `upstream`，没有才回退 `request`/`estimated` + `output_seconds=unavailable`；不得一律标记 unavailable。C 组完成秒数需要轮询路径独立捕获，但金额继续按现有请求秒规则，不改变扣费。

### 10.6 验收矩阵

| # | 门槛 | 验证方式 |
|---:|---|---|
| 1 | 49 个视频模型用量与来源分类正确 | 代码路径/夹具覆盖 A/B/C/D 全部组；每类代表模型真实上游调用；不做 49 次付费生成 |
| 2 | B1/B3 数量与计费依据一致 | B3 quantity 能由 B1 facts 或请求事实推导；推不出时省略 quantity，不强行相等 |
| 3 | 金额、扣费、退款不变 | 同输入/同配置前后对比；GPT Image、Nano Banana、Plan、TA、PAI B/C/D 各代表；含 TVC 退款路径 |
| 4 | 开关关闭完全兼容 | B1/B3 JSON、事件条数、`record_version` golden；历史行不回填 |
| 5 | 三库与回滚 | SQLite/MySQL/PostgreSQL 全新建库、升级、二次启动；新列可空/默认空，旧镜像可跑新 schema |
| 6 | TA 零结算留痕 | 固定断言 `status=settled`、`total_amount=0`、无 `billing_quantity`；报告标记“已识别、未修复” |

### 10.7 P1-B 边界与不做项

P1-A 包含：pending→settled 的正常版本递增、facts 变化触发的正常 diff、`supersedes_event_id` 版本链。

P1-B 仍独立冻结：未知受理、重复提交/幂等、异常退款、人工对账、复杂修正编排。

本期不做：媒体计费口径变更（TA 零结算修复、PAI C 组实际秒改价）、完整表达式对 Harness 开放、P1-B 状态机。

### 10.8 A1 实现与合并状态（2026-11-28）

> **状态更新（2026-11-29）**：A1 已合并到 `harness-api`（`c6ae2a125`），A2 第一切片已合并（`c5544b5c7`）；后续 P0.2 收尾镜像 `harness-api-20261129-4a90023` 已部署（见 §10.13），媒体开关保持关闭。MySQL 8.0.43 账本迁移/升级/读写通过；PostgreSQL 未验证。以下开发过程记录保留，不覆盖历史。

已实现（分支 `feat/harness-p1a-media-ledger`）：

- `relay/common/media_facts.go`：facts schema、五来源校验、十进制规范化、canonical JSON。
- `setting/harness_media.go`：`HarnessMediaLedgerEnabled` 单一开关。
- `relay/common/relay_info.go`：请求级采样、`MediaFacts`、`RecordObservedImageCount`（GPT Image 走 `UpdateImageCount`）。
- `relay/channel/gemini/*`：native/chat/responses 同步、流式与 Imagen 的 inlineData 张数捕获；只记录事实，不进入计价。
- `controller/relay.go` + `model/task.go`：Plan/任务提交事实持久化（仅 `/v1/videos`；`requested_seconds` 有则记、`output_seconds=unavailable`）。
- `model/harness_ledger.go` + `service/harness_ledger_query.go` + `service/quota.go`：B1 `media_usage`、diff、版本链、开关关闭零变化。
- 评审修正：B1 因 token/usage 变化产生的新版本继承已发布 facts（不会被空事实列表擦除）；`image` 维度数量强制整数；Gemini 非图片 `inlineData` 不计入 image count。

已运行：

- `go build ./...`。
- `go test ./relay/common ./relay/channel/openai ./relay/channel/gemini`：facts 校验、GPT Image 同步/SSE/JSON-SSE/中断、Gemini 同步/流式/Imagen 张数捕获。
- `go test ./service`（全量）：B1/B3、版本链、开关关闭零变化、金额不变。
- `go test ./controller -run TestTaskMediaFactsCapturesRequestFacts`：Plan/任务提交事实。
- `go test ./model -run 'TestHarnessLedgerMigrateIsIdempotent|TestHarnessLedgerMediaFactsRoundTripAcrossDialects|TestHarnessLedgerMediaFactsColumnUpgradesLegacyTable|TestTaskBillingContextMediaFactsJSONRoundTrip'`：SQLite + **MySQL 8.0.43** 的 AutoMigrate 两次、旧表升级加列、新列写入/读取、任务 private_data 重启恢复均通过；PostgreSQL 在本机跳过（无服务/psql/WSL/Docker）。
- `go test ./router -run TestHarness`：Harness 路由端到端回归；`TestHarnessGatewayEndToEnd` 通过真实 HTTP 断言 B1 `media_usage` 的图片张数为 JSON 整数。
- `go test ./relay`：任务/图片 relay 回归。
- 全量 `go test ./...` 在本机运行中内存耗尽中断（runtime fatal，不是测试断言失败）；受影响包已改为 `-p 1` 顺序执行并通过。全量回归仍需在 CI 或高内存环境重跑。

生产环境使用 MySQL；本次 MySQL 8.0.43 实库的 AutoMigrate、旧表升级、写入/读取已通过。PostgreSQL 仍是项目三库规范的一部分，补齐前不能宣称三库兼容。

未完成：PostgreSQL 实库验证（本机 `TEST_POSTGRES_DSN` 未配置、无 PostgreSQL 服务/WSL/Docker）、全量回归、Harness 联调。按生产 MySQL 口径 A1 已闭环；按项目三库规范，当前不得宣称三库兼容。A2 未开始。

### 10.9 A2 实现清单（2026-11-28 冻结，未开始）

A2 覆盖 49 个视频模型：TA A 组 14、PAI B 组 19、PAI C 组 8、D 组 8。不要求 49 个模型全部付费生成；代码路径/夹具全覆盖，每类代表模型做有预算的真实调用。

**1. 视频 Facts 采集**

- TA 14：上游 `output_seconds` / `input_seconds` 有则记 `upstream`，缺失记 `unavailable`；不改金额。
- PAI B 19：`output_seconds` 实测记 `upstream`，`reference_seconds` 记 `request`，两者 source 分开；表达式不变。
- PAI C 8：轮询完成观测通道独立捕获实际输出秒；B1 记录 `upstream`，金额继续按现有请求秒规则。
- D 8：有 `usage.seconds` 记 `upstream`，没有则保留 `request`/`estimated` 事实并把 `output_seconds` 记 `unavailable`；不得一律标 unavailable。

**2. 完成事实合并**

完成轮询把实际用量合并进 `TaskBillingContext.MediaFacts`，`recordTaskHarnessSettlement` 读取并进入 settlement correlation；B1 diff 正常产生 `record_version + 1` / `supersedes_event_id`，空事实不得擦除已发布 facts。

**3. B3 商业账本字段**

- `billing_basis`：allowlist 草案 `token` / `image` / `video_second` / `reference_video_second` / `per_call`；`mixed` 仅在 Harness 明确同意后使用。
- `billing_quantity` + `billing_quantity_source`。
- `billing_components[]`：每项 `basis` / `quantity` / `source`；金额仍以 `billing.base_amount` / `total_amount` 为权威。
- B3 diff：`harnessCostDiffers` 比较 quantity、source、components、basis；金额未变不得产生 cost 事件，数量变化产生正常版本链。
- 历史行保持 `billing_basis=token`，不回填、不改写。

**4. 表达式快照与版本暴露**

- `HarnessLedgerEvent` 新增 `BillingExpr`、`BillingExprHash`、`BillingExprVersion`（A2 迁移列）。
- B3 wire 新增 `cost_calculation_version`、`billing_expr_hash`、`billing_expr_version`；`procurement_price_version` 已存在，沿用字段名。
- `CostCalculationVersion`、`PricingVersion` 内部已有，不从零开发；A2 只补 B3 暴露与表达式快照持久化。

**5. 验收与测试**

- 49 模型夹具覆盖 A/B/C/D 组；代表模型真实调用有预算上限。
- 金额/扣费/退款不变，含 TVC 退款路径与 PAI C 组。
- TA ZeroSettlement：`status=settled`、`total_amount=0`、无 `billing_quantity`；标记“已识别、未修复”。
- 开关关闭 golden：B1/B3 JSON、事件条数、`record_version` 与旧版一致；历史行不回填。
- MySQL 8.0.43 + SQLite 迁移/升级/重启；PostgreSQL 待补；全量测试在 CI/高内存环境重跑。

**6. 契约沟通**

A2 开工时把 §10.3/§10.4 与最终 JSON 示例作为“实现基线通知”发给 Harness，不等审批、不停止开发；给对方一个异议窗口。`billing_basis` 新枚举、数量来源和金额解释仍需保持可对账，若对方提出差异，按具体差异协商。

**7. 不做项**

TA 零结算修复、PAI C 组实际秒改价、完整表达式对 Harness 开放、P1-B Pending/幂等/异常退款状态机，均不纳入 A2。

### 10.10 A2 第一切片进度（2026-11-28）

> 合并状态（2026-11-29）：A2 第一切片已提交 `c5544b5c7` 并推送 `harness-api`；后续 P0.2 收尾镜像 `harness-api-20261129-4a90023` 已部署（见 §10.13），媒体开关关闭。以下为代码与测试状态，A2 整体仍未验收。

已落地（待整体验收）：

- B3 账本列与 wire：`billing_quantity`、`billing_quantity_source`、`billing_components`、`billing_basis`、`cost_calculation_version`、`billing_expr_hash`、`billing_expr_version`；`procurement_price_version` 沿用。
- B3 diff：`harnessCostDiffers` 比较数量/来源/组件/basis/表达式 hash/version；数量变化生成 `cost_correction` 版本链，金额不变不重复计费。
- 完成事实合并：`MergeTaskCompletionMediaFacts` 在 `finalizeTerminalTask` 结算前合并 `TaskInfo.UsageFacts`；immediate terminal 在 `LogTaskConsumption` 前合并；缺失键不覆盖已发布事实。
- 基础派生：Plan `per_call`、C 组请求秒、A 组 output（缺失不伪造）、B 组 requested+reference、D 组 seconds、同步图片 observed/requested。
- 退款抑制：`refunded` B3 不输出 quantity/components/basis 媒体字段。
- TA ZeroSettlement 识别测试：`status=settled`、`total_amount=0`、无 `billing_quantity`，标记“已识别、未修复”。

已验证：

- `go test ./service`（全量）通过。
- `go test ./model`（SQLite + MySQL 8.0.43）账本迁移、旧表升级、B3 字段 roundtrip 通过；PostgreSQL 跳过。
- `go test -p 1 ./relay/common ./relay/channel/openai ./relay/channel/gemini ./router`、`./controller` 定向、`./relay` 通过。

未完成：49 个视频模型的完整夹具矩阵与每类代表模型真实上游调用（需预算）、全量 `go test ./...`（本机 OOM）、PostgreSQL 实库、Harness 联调。A2 整体仍未验收。

### 10.11 生产部署与冒烟（2026-11-29）

> 本节为 A2 首切部署记录；后续 P0.2 收尾镜像 `harness-api-20261129-4a90023` 已部署，最终状态见 §10.13。

- 镜像：`ghcr.io/uskyu/new-api:harness-api-20261128-c5544b5`，pull digest `sha256:c677003c1cb24d25be56812ed1170c8e0f0bf344fd52dba4ed7eab90f9b8cd05`
- 旧版本：`harness-api-20261128-ae5b00b`
- 部署前备份：`/opt/new-api/backups/newapi_db_before_p1a2-20261128-170131.sql.gz`（6.17MB）、`/opt/new-api/backups/docker-compose.yml.before-p1a2-20261128-170131`
- 健康：容器 healthy；`/api/status` 200；版本头 `X-New-Api-Version: harness-api-20261128-c5544b5`
- 只读检查：`/api/pricing` 200（71948 bytes）；有效分组临时 token 的 `/v1/models` 200
- 零费用路由：不存在模型返回 503 `model_not_found`，响应含 request id；临时 token 已删除
- 内部契约：`/internal/v1/gateway/health` 无凭证 401，`GATEWAY_UNAUTHORIZED`/`retryable=false`/`request_id`
- 数据库：`harness_ledger_events` 新增七列已存在（`media_facts`、`billing_quantity`、`billing_quantity_source`、`billing_components`、`billing_expr`、`billing_expr_hash`、`billing_expr_version`）；现有 ledger 行 3976；启动日志无迁移错误
- 开关：`HarnessMediaLedgerEnabled` 不存在，媒体账本保持关闭
- 未执行：Harness JWT/B1/B3 媒体真实联调、付费上游调用；A2 整体未验收
- 回滚：恢复上述 compose 备份并重建旧镜像即可；数据库新增列是 additive，旧镜像可继续运行

### 10.12 Harness V2.3 修订 4 复测责任排查（2026-11-29）

以下为生产只读核查结果，时间为 UTC；未做付费生成调用，未修改生产数据。

| 事项 | 证据 | 责任归属 | 处理建议 |
|---|---|---|---|
| Seedance 400 | 供应商 `/api/pricing` 200（84,224B）仍列 `seedance2-fast-720p-once-1`（`tier("per_video",0.52)`，group `pai-seedance-按次`）；`/v1/models` 200 仍列 once-1/3/4。渠道 69 是唯一声明且唯一启用 Ability；日志 100797/8/9 与 09:51-09:53 五笔均为 400 `MODEL_DISABLED`，上游型号 `seedance2-4-5-720p`，quota=0。供应商定价中无 4-5；once-3→4-4、once-4→4-6。 | 直接供应商（其上游模型被禁用；`/v1/models` 可能未同步） | 先向供应商要恢复 ETA/替代路由；若无法短期恢复，按精确 ignored_models 临时下架，Plan 17→16，A3/ETag 以实际响应为准 |
| Nano Banana 301 | 日志 100817/818（11-28 17:29:49/17:32:02），渠道 71，1K/2K，301，quota=0，无 settlement/ledger；UUID `bdbe6e6b...`/`b50afd95...`。Gemini adaptor 直接插入模型名，Go 会对空格编码；供应商 HEAD 编码 URL→405、空 POST→400 `contents is required`；`api_request.go` 的 `ErrUseLastResponse` 使 301 不被跟随。 | 未知（上游瞬时 301）；我方 URL 显式编码是潜在缺口，但尚无证据是本因 | 向供应商要 Location/请求日志；我方补 sanitized Location/status 记录和 URL 编码测试；不自动跟随、不转发 key |
| Wan3 参考图 99% pending | UUID `5487119e...` → settlement 16152 / request `202611281008...` / task `task_B6a16...`，pending，$0；ledger 3925/3926 pending，tokens 0，`usage_source=unavailable`；task 214 IN_PROGRESS 99%，submit 10:08:23，start 10:10:24，无 finish；供应商同任务 GET 200 `in_progress 99%`。 | 直接供应商为主；我方缺少终态超时/pending 结算策略 | 升级供应商任务；继续轮询；明确 task timeout/refund 策略（P1-B 边界） |
| Wan3 旧任务 410 | task 158 SUCCESS 100%，finish 11-25 01:03:34，channel 81，`wan3-480p-second-1`，quota 80,000；settlement 15676 settled $0.16（UUID `54159f04...`）；结果 URL 仍存。CDN HEAD→404，供应商 metadata GET→200，供应商 `/content`→502，旧 task token 的网关 content→401。无 purge 记录。 | 直接供应商存储/留存策略 | 要供应商 TTL/删除事件；我方补本地留存/归档策略，不能依赖供应商 URL |
| Nano 历史 | 所有 Nano settlement 均为 settled：1K 21/$0.189、2K 5/$0.045、2.1 4K 4/$0.044、Pro 1K/2K/4K $0.064/$0.064/$0.048；无 pending/failed。11-27/28 两次 1K 成功 $0.009（15990 有 `hrq_banana_mime_20261127`；16060 无 Harness ID），两次 301 见上，无 4K。历史 4K：11-25 05:35 settled $0.011（109.5s）；11-20 16:46 500、11-24 16:41 Pro2K 524，quota 0。 | 历史超时为我方代理/供应商延迟（已修）；301 为供应商 | 补 Harness UUID；确认 11-28 成功单无 ID 的原因；保留 600s 超时 |
| 40,594 tokens | settlement/ledger/logs/tasks 中无精确 40594。最近为 settlement 16015，request `202611280714...`，UUID `dea1f3cc...`，40,105+485=40,590，`usage_source=upstream`；ledger usage 3655/cost 3656 均 40,590；B1/B3 一致，$0.0004198147。另 40,602（UUID `e9a5da1d...`）也为 upstream。 | 未知 | 要 Harness 给精确 request/UUID；若为 40,590，说明 4 token 差异 |
| TVC 4 UUID/8 请求 | 4 个 UUID 在 settlements/ledger/logs/tasks 均 0 行；8 个网关 request_id 各自 3 条 type=5 日志（共 24，quota 0）；无 type=2 扣费、无 settlement/ledger/task。15 号文档的“USD 0.52×8 预扣/退款”已校正为：按 `PreConsumeBilling` → `DoRequest` 顺序可证预扣发生，失败后进入异步 `BillingSession.Refund`；数据库不保存预扣/退款流水，不能单独证明退款完成。 | 我方（预扣/退款无持久化审计；UUID 未落库；80/82 abilities 过宽）+ 直接供应商 69 503 | 绝不能编造 UUID 映射；退款完成需服务端日志/余额基线取证；补持久化审计属 P1-B；收窄 abilities；要 Harness 给 UUID 时间戳 |
| 11-28 8 笔 400 | 3 笔 12:47 + 5 笔 09:51-09:53，全部 channel 69 `once-1`，同 400 `MODEL_DISABLED`（4-5），quota 0；tasks/settlements/ledger 0。 | 直接供应商；我方目录继续广告 | 供应商修复/替代路由；无法恢复则精确下架 |
| A3 | `HarnessCatalog` v12：chat30/video49/image10/plan17/audio0；106 candidates，全部有价（`/api/pricing` 106）；21 启用渠道、145 启用 abilities，无禁用。路由顺序 chat 64/79/65/84/73/72/75/74/76/77，video 68/67/78/81/83，image 70/71，plan 66/69/80/82。Entitlement：`GET /v1/models` + JWT `gateway.catalog.read` + ETag/304。Failover trace log 99628：ch69 503→ch80 503→ch82 503，无扣费。 | 不适用（目录/运营证据） | 下架后重拉 A3；补 real JWT/304；补同步日志留存 |

**结论**：Seedance/Nano 301/Wan3 99%/410 的主要责任在直接供应商或其上游；视频错误契约、TVC 持久化、A3 目录隔离是我方需要修的部分。A2 账本代码已部署但开关关闭，Harness 看到的仍是旧版账本。

### 10.13 P0.2 / A2 收尾增量与生产部署（2026-11-29）

**代码增量**

- P0.2 稳定错误码：`request_invalid`、`model_spec_unsupported`、`upstream_model_disabled`、`upstream_rejected`、`upstream_redirect`、`upstream_unavailable`、`upstream_rate_limited`；保留 V2.3 原有 503 `model_not_found`、429/`Retry-After` 和鉴权外形。
- 301：不自动跟随；记录 sanitized `Location`/status；任务/同步路径映射为 502 `upstream_redirect`，不向客户端转发上游 Location。
- 任务插件本地校验：缺失字段返回 `request_invalid`（`/v1/videos` 缺 prompt 已实测），不再出现空 code。
- A2 隔离：`HarnessMediaLedgerSubjectAllowlist` / `HarnessMediaLedgerModelAllowlist`，精确匹配、逗号/换行分隔；全局开关仍默认关闭；任务按提交时决策冻结。
- Kling input/output：输入组件使用 `input_video_second` basis，输出仍 `video_second`；`input_video_second` 属待 Harness allowlist 确认的新增枚举，未开启账本前不生效。
- PAI C 差异测试：B1 输出 8s upstream、B3 请求 10s request、金额不变。
- 76 模型矩阵：Video 49（A14/B19/C8/D8）+ Plan 17 + Image 10，逐模型名称覆盖；首版使用组级代表表达式，生产真实表达式拓扑修订见 §10.14。
- ignored_models 回归：手动移除 + 精确忽略后，下一轮同步不会重新加回。
- CI：backend job 增加 MySQL 8.2 与 PostgreSQL 15 service 和 `TEST_*_DSN`。

**生产部署**

- 镜像：`ghcr.io/uskyu/new-api:harness-api-20261129-4a90023`，pull digest `sha256:a8a30428381f761f59bffd76cbd6dc5b0f2e2e3c576813d841d577769629f948`
- 部署前备份：`/opt/new-api/backups/newapi_db_before_p02final-20261129-093705.sql.gz`、`docker-compose.yml.before-p02final-20261129-093705`
- 健康：容器 healthy，`/api/status` 200，版本头 `harness-api-20261129-4a90023`
- 生产冒烟：不存在模型 503 `model_not_found`（原契约保持）；`/v1/videos` 缺 prompt 返回 400 `request_invalid`（不再空 code）；内部 health 无凭证 401 contract
- 数据库：ledger 4002 行；`HarnessMediaLedgerEnabled` 不存在，账本关闭
- 未执行：Nano 301 真实复测、Seedance MODEL_DISABLED 真实复测、Harness JWT B1/B3、付费上游调用
- 回滚：恢复上述 compose 备份并重建旧镜像 `harness-api-20261129-55ac744`（再前为 `harness-api-20261128-c5544b5`）

### 10.14 完整 CI 与生产计费配置审计（2026-11-29）

**完整 CI 首次全绿**

- 手动 `workflow_dispatch` run `46250994065`，提交 `5b870d7b8`；前端 typecheck/test、后端 vet/build/test 全部通过。
- 包含本节的 76 行 fixture、JWT 正负向和 B1/B3 allowlist 回归的 run `46254492477`，提交 `4f64d4868`，再次全绿；后端实际运行 MySQL `8.2.0` 与 PostgreSQL `15.20`。
- 首次失败的 `TestDeleteRedemptionBatch/mysql|postgres` 是测试库隔离问题：CI 的多个 Go 测试包共享 `newapi_test`，该用例却断言库为空。已改为外部数据库每条用例独立建库，并补充 `Option` 迁移与 legacy token 截止时间初始化；业务代码未改。
- 该用例 SQLite 定向通过；完整 CI 在 Linux/MySQL/PostgreSQL 通过。

**JWT → allowlist 链路补测**

- 新增 `TestHarnessJWTSetsVerifiedSubjectForMediaLedger`：真实签名 JWT 经 `HarnessJWT` 校验并映射 service token 后，`ContextKeyHarnessSubject` 被写入；同一请求调用 `GenRelayInfo` 后 `MediaLedgerEnabled=true`。
- 新增 `TestHarnessJWTMediaAllowlistRejectsMismatchedIdentity`：表驱动覆盖 subject 不匹配、model 不匹配、非 JWT 调用者无 verified subject 三种拒绝场景，均断言 `MediaLedgerEnabled=false`。
- 新增 `TestMediaLedgerAllowlistControlsB1B3` 与 `TestMediaLedgerAllowlistControlsSyncImageB1B3`：把 allowlist 决策冻结到 task/同步请求后，正例断言 B1 `media_usage` + B3 quantity/components 存在；反例即使携带 facts，也断言 B1 无 `media_usage`、B3 保持 `token` 且无数量/组件。
- 尚未执行：JWT 驱动真实上游媒体请求后查询生产 B1/B3。原因是生产媒体开关仍关闭、未做新的付费上游调用；该段仍属于开启前的联调验收项，不能写成已通过。

**生产 `billing_mode` / `billing_expr` 只读审计**

审计方式：只读生产 options（`billing_setting.billing_mode`、`billing_setting.billing_expr`、`billing_setting.plugin_billing_expr`），不改配置、不调用上游。当前值：

| 配置 | 数量/状态 |
| --- | --- |
| `billing_mode` | 140 项：`tiered_expr` 122、`ratio` 18 |
| `billing_expr` | 122 项 |
| `plugin_billing_expr` | `{}` |

76 个 media 模型与真实计费模式对应关系：

| 池/组 | 数量 | 生产模式 | 真实表达式拓扑 |
| --- | ---: | --- | --- |
| Video A | 14 | 全部 `tiered_expr` | `output_seconds`；其中 Kling with-video 2 个同时含 `input_seconds`，happyhorse edit 1 个 tier 名为 `video_edit_seconds` |
| Video B | 19 | 全部 `tiered_expr` | 含 `reference_seconds` 的条件式，参考秒存在时按请求秒+参考秒 |
| Video C | 8 | **全部 `ratio`** | 无 `billing_expr`，沿用 ModelPrice × 请求秒；当前 B3 继续按请求秒解释 |
| Video D | 8 | `tiered_expr` | MiniMax 4 + muse 1 + flash 720p-second-2 为 `seconds`；flash 480p-second-1、720p-second-1 实为 reference-aware 表达式，走 B 组派生分支 |
| Plan | 17 | 全部 `tiered_expr` | 全部 `tier("per_video", 常量)` |
| Image | 10 | **全部 `ratio`** | 无 `billing_expr`；GPT Image 与 Nano Banana 均沿用既有 ModelPrice/倍率路径 |

审计结论：

- 76 个模型全部存在于 `billing_mode`；不存在“模型无计费模式”的静默缺口。
- 已新增受版本管理的 76 行 fixture `service/testdata/media_model_matrix.json`（标注来源与 2026-11-29 只读快照）：逐模型保存 `pool/group/model/mode/expr`。`TestMediaModelCoverageManifest` 现在逐模型校验模式、表达式可编译、`ExprHash`/`ExprVersion` 透传、真实派生分支，并覆盖 A 组 Kling with-video 的 `input_video_second` 组件和 D 组两个 Flash second-1 的 requested+reference 分支；模型集合缺/多、模式或拓扑漂移都会失败。
- 该测试锁定的是**计费模式/表达式拓扑与 B3 派生分支一致性**（fixture 只是当前生产配置快照）；生产单价调整后应同步更新 fixture，不能把 fixture 当成线上实时价格源。
- 未发现需要改代码的配置错配。Video C 的 8 个 ratio 模型按既有“请求秒、金额不变”口径处理，不纳入本期改价。

### 10.15 P1-A 最终研发收口（2026-11-29）

本轮不修改计费公式、金额、扣费或退款逻辑，只修媒体账本解释/来源、错误响应和账本入口隔离。

**代码修复**

| 缺口 | 修复 |
| --- | --- |
| B 组无参考视频 | `harnessTaskMediaBilling` 在 reference 事实缺失时输出 requested 数量与 requested 组件；显式 `reference_seconds=0` 保留为 request 事实并输出零值 reference 组件；不再把未知 reference 伪造成 0 |
| Reference 来源 | 提交阶段正数 reference 为 `estimated`，显式 0 为 `request`；完成阶段 `reference_seconds`/`input_seconds` 为 `upstream` |
| 插件 429 | 进入插件错误渲染前设置 `Retry-After`：合法插件显式值 > 合法上游值 > 60 秒；插件值同样做长度/CRLF/delta-seconds 或 HTTP-date 校验 |
| 非 JWT correlation | `RequestId` 复制的 Harness header 在非 JWT/未启用 JWT 分支被清除；同步结算 correlation 再校验已验证 subject；普通 sk 请求不生成 Harness B1/B3 事件 |

**兼容性规则**

- Harness 已验证 subject 使用 `request_invalid` 等稳定任务错误码；普通 sk 保留原有非空 `invalid_request`，空错误码补为 `invalid_request`。
- 上游任务失败：Harness 使用稳定 `upstream_*` 码；普通 sk 保留旧 `fail_to_fetch_task`（无插件渲染路径）或原有的状态派生 legacy 码（插件路由）。
- 媒体 allowlist：全局开关开启时 subject allowlist 必须非空，否则 fail-closed；subject 命中后 model allowlist 为空表示不限制模型，非空才精确匹配。
- 固定 ID、固定时间戳新增 `TestHarnessLegacyWireGolden`，覆盖完整 pre-A2 B1/B3 JSON；switch-off 下新字段必须完全省略。

**验证**

- `TestReferenceAwareMediaModelsCoverAllReferenceScenarios`：21 个 reference-aware 模型 × 无 reference / 显式 0 / 正数估算三场景。
- `TestTaskMediaFactsPreservesReferenceZeroAndSource`、`TestMergeTaskCompletionMediaFacts`、B 组单测覆盖来源与零值。
- `TestMediaLedgerAllowlistControlsB1B3`、`...SyncImageB1B3` 覆盖同步图片/异步任务/退款路径的 B1/B3 门禁。
- `TestHarnessJWTMediaAllowlistRejectsMismatchedIdentity`、`TestHarnessJWTClearsUnverifiedHarnessCorrelation`、`TestRecordRelayHarnessSettlementRejectsUnverifiedCorrelation` 覆盖 JWT/allowlist/伪造 header。
- 已运行定向：`go test ./service`、`./middleware` 相关、`./relay` 任务、`./controller` 任务、`./setting` 均通过。
- 完整 CI run `46281559345`，提交 `82ca8c448`：前端 typecheck/test、后端 vet/build/test 全部通过；MySQL `8.2`、PostgreSQL `15` 实际执行，SQLite 包测试通过。

**交付状态**

- 代码提交：`82ca8c448`（`fix(harness): close media reference, error, and ledger isolation gaps`）。
- GHCR 镜像：`ghcr.io/uskyu/new-api:harness-api-20261129-82ca8c4`，digest `sha256:28272445731e913fca7081c611e42229ffaba2b0efa2b89ce8d006cacf7649da`。
- 生产媒体账本开关保持关闭；生产已部署本镜像，未执行付费上游调用。
- P1-B（pending/幂等/未知受理/异常退款状态机）和 TA ZeroSettlement 仍冻结，不在本轮修复。

### 10.16 生产部署与冒烟（2026-11-29）

**部署**

- 镜像：`ghcr.io/uskyu/new-api:harness-api-20261129-82ca8c4`，pull digest `sha256:28272445731e913fca7081c611e42229ffaba2b0efa2b89ce8d006cacf7649da`。
- 回滚基准：compose 备份 `/opt/new-api/backups/docker-compose.yml.before-p1afinal-20261129-162108`，数据库备份 `/opt/new-api/backups/newapi_db_before-p1afinal-20261129-162108.sql.gz`；旧镜像 `harness-api-20261129-4a90023`。
- 容器：new-api 已重建，状态 `running` / `healthy`；版本头 `X-New-Api-Version: harness-api-20261129-82ca8c4`。

**冒烟**

- `/api/status` 200；`/api/pricing` 200。
- 普通 sk 调用不存在的模型：503 `model_not_found`，原有契约保持。
- 普通 sk `/v1/videos` 缺 prompt：400 `invalid_request`，确认 P0.2 稳定码没有破坏普通调用者；Harness stable `request_invalid` 依赖真实 JWT，生产侧未强行伪造测试（本地 CI 已覆盖）。
- `/internal/v1/gateway/health` 无凭证：401 contract。
- `harness_ledger_events` 4014 行；`HarnessMediaLedgerEnabled` 等媒体开关 options 不存在，媒体账本保持关闭。
- 部署后日志未发现 panic/fatal/migration failed/data too long。
- 未执行付费上游调用。

### 10.17 480P 逻辑 ID 金丝雀与服务守卫（2026-11-30）

本轮范围经确认仅做 Seedance 2.0 480P 金丝雀，A3 新增逻辑 ID，保留原始精确 ID。

**服务守卫**

- `supplyvideo` 插件新增：
  - 正常逻辑 ID `seedance2-480p-second`（参考能力入口）；
  - 无参考逻辑 ID `seedance2-480p-second-noref`；
  - 两个 ID 均可解析并映射到上游候选；`-noref` 收到 `reference_video` 时服务端明确拒绝，图片输入不受影响。
- 异步任务重试边界：
  - 上游 2xx 后的读取/解析/taskId/taskData 错误一律 `NoRetry=true`；
  - `DoRequest` 网络错误与上游 5xx 视为 `ambiguous_upstream_outcome`，停止自动换渠道，避免重复任务/扣费；
  - 429、普通 4xx、307 保留原策略；`upstream_model_disabled` 400 明确未受理，允许切下一候选；
  - 307/Harness 301 映射的 `upstream_redirect` 保留重试。

**生产金丝雀配置**

| 逻辑 ID | 候选渠道 | 映射 | 价格 |
| --- | --- | --- | --- |
| `seedance2-480p-second` | 1002 → 1003 | exact-2 → exact-1 | 0.08 USD/参考秒规则 |
| `seedance2-480p-second-noref` | 1001 → 1003 | exact-3 → exact-1 | 0.07 USD/秒 |

- 新增渠道 1001/1002/1003，均克隆渠道 68 的类型/base_url/key/group；`settings` 同时写入 `task_extend_plugin_keys=["supplyvideo"]` 和 25 个精确模型 + 2 个逻辑 ID 的 `upstream_model_update_ignored_models`，防止全局 5 分钟同步重写。
- `IntelligentRouting.video` 顺序变为 `[1001,1002,1003,68,67,78,81,83]`：
  - 正常 ID 无 1001 ability，实际顺序 1002→1003；
  - noref ID 实际顺序 1001→1003。
- 原始 49 个视频精确 ID、旧价格、旧 ability 均保留；A3 预计 video 49→51，`catalog_version` 以实际接口为准。
- 首次尝试曾被全局上游同步把新渠道补成整组 25 个模型；已回滚并修正 ignored list 后重新应用，当前 1001/1002/1003 的 models 分别为单 ID/单 ID/双 ID，abilities 共 4 行。
- 应用后已等到全局 5 分钟同步执行：`upstream_model_update_last_check_time` 已更新，但 1001–1003 的 models 和 abilities 保持逻辑 ID 配置不变，ignored list 生效。

**部署与验证**

- 镜像 `ghcr.io/uskyu/new-api:harness-api-20261130-975c7f5`，digest `sha256:628a1d8908b7912525676a115b331916f0648c6f31757fe72845bf6a10a0b843`。
- 完整 CI run `46348494749`，提交 `975c7f5`：前端、后端通过；MySQL 8.2/PostgreSQL 15/SQLite 通过。
- 生产容器 healthy；版本头 `harness-api-20261130-975c7f5`；`/api/pricing` 200 且包含两个逻辑 ID；镜像二进制中可检出两个逻辑 ID。
- 2026-11-30 复核：1001/1002/1003 的 models 与 abilities 保持配置不变；video 池（1001/1002/1003/68/67/78/81/83）enabled ability 并集为 51；`/api/pricing` 返回 108 个模型，两个逻辑 ID 均在列。
- 生产 A3 需要真实 Harness JWT，未在本地伪造；由 Harness 复测确认 `catalog_version` 与 51 个 video 模型。
- 截至本节部署时媒体账本关闭；2026-11-30 晚些时候已按 §10.18 的 `harness-gateway` + 三模型白名单受控开启。

**真实付费调用验证（2026-11-30）**

- 使用生产临时 token（测试后已删除，未保留长期凭据），提交两笔 480P/4 秒真实任务：
  - 正常 ID `seedance2-480p-second` → task `task_HfKXEwwHOEQu8OkjB9bCnWTLUEmbTFzj` → 渠道 1002 → 上游 `seedance2-480p-second-2` → SUCCESS 100%；
  - `seedance2-480p-second-noref` → task `task_cQgvjxARoxTKH6zf3jFtZffN77iI3Ygt` → 渠道 1001 → 上游 `seedance2-480p-second-3` → SUCCESS 100%。
- 结算：
  - 正常 ID：quota 160000，B3 `base_amount=0.32`、`total_amount=0.32 USD`；
  - noref ID：quota 140000，B3 `base_amount=0.28`、`total_amount=0.28 USD`；
  - 两笔合计约 USD 0.60。
- 两笔产物通过 `/v1/videos/{id}/content` 下载，HTTP 200、`video/mp4`，文件头 `ftypisom`，大小 719333 / 668383 bytes。
- `-noref` 带 `reference_video` 的请求返回 400 `invalid_request`（`model does not accept reference_video`），未创建第三个任务，未产生上游调用。
- 临时 token 已删除；任务/结算日志保留作为测试证据。

**回滚**

- 脚本目录 `/opt/new-api/seedance-480p-canary-20261130`；apply/rollback 均带 compose+DB 备份和验证 SQL。
- 本轮 apply 备份：`/opt/new-api/backups/seedance2-480p-canary/20261130T035659Z-apply`。
- 首次失败试验已回滚；回滚脚本已修复 video 数组恢复逻辑，并放宽 AUTO_INCREMENT 误报。

### 10.18 P1-A2 受控开启与 Wan3 超时核验（2026-11-30）

**P1-A2 媒体账本**

- 生产 options 已写入：
  - `HarnessMediaLedgerEnabled=true`
  - `HarnessMediaLedgerSubjectAllowlist=harness-gateway`
  - `HarnessMediaLedgerModelAllowlist=Nano Banana 2.1 1K,seedance2-480p-second-1,seedance2.5-flash-480p-once-2`
- 三个模型分别覆盖图片、按秒视频、按次视频；未配置全局模型开放。
- `HarnessSubjectTokenMap` 生产值为 `{"harness-gateway":5}`，token 5 enabled/unlimited，subject 不需等待 Harness 额外提供。
- 已重启 new-api 加载 options；`/api/status` 200、容器 healthy、版本头 `harness-api-20261130-975c7f5`，启动日志无 panic/fatal。
- 备份 `/opt/new-api/media-ledger-20261130/backups/options-before.sql`，回滚脚本 `/opt/new-api/media-ledger-20261130/rollback.sh`。
- 本地定向测试 `TestHarnessMediaLedgerEnabledForAllowlists` 与媒体账本结算测试通过。
- 真实 B1/B3 字段仍需 Harness 用真实 JWT 对新请求复测；开关在提交时冻结，旧任务不会补媒体字段。

**P0-2 视频错误契约与 TA 用量传播**

- PR #3 已合并（merge commit `558fb59e4`），改动 6 个文件；PR CI run `46659942556` 与合并后 Package run `46665953820` 的后端、前端、三平台打包均通过。
- P0-2：Harness 视频提交的 400 和 5xx 都进入统一错误出口；400 保持稳定 validation code，5xx 使用 `upstream_unavailable`/明确 task code；均带 `request_id`、`retryable=false`；普通 API Key 保持旧结构。
- TA：`RecalculateTaskQuotaWithUsage` 将终态 total tokens 传入 settlement；表达式、adaptor adjustment 和 token fallback 路径都覆盖；已有 pending B1 时生成 `usage_correction`，`total_tokens_known=true`、`split_unknown=true`，B3 金额不变。
- 定向测试通过：controller/middleware/router 错误契约用例、TA 40594-token 账本回归、`go build ./...`。
- 生产镜像 `harness-api-20261201-558fb59` 已从 GHCR 拉取并部署（digest `sha256:0d28af699d78f2221da2df3f542de4a1e65d4f72279e8ba0c85a1621aaafa752`）；公共版本头确认，容器 healthy。真实 Harness JWT/新任务复测待执行。

**Wan3 历史与当前任务**

- `seedance2-fast-720p-once-1` 在 11-07 至 11-26 有 68 次 SUCCESS、3 次 FAILURE，最后一次成功为 2026-11-26 06:32 UTC；不是纯占位数据。
- Wan3 已完成任务中，最长记录为 1.424 小时失败任务；成功最长 0.855 小时；全库已完成任务没有超过 72 小时的记录。
- 当前 Wan3 参考图任务 `task_B6a16r4mFXc6s1hqIcdwmfpyRUOlh2lT`（id 214）已于 2026-12-01 10:08 UTC 进入 `FAILURE / Task timed out`，settlement 16152 已 `refunded`；生产超时为默认 4320 分钟。
- 生产 `async_task_poll` 系统任务每 30 秒成功执行；超时 sweep 和 B3 refunded 已由回归测试覆盖。
- 生产 72 小时全局超时保持不变；受控短超时应在测试环境/mock 中执行，不通过缩短生产全局值来验收。

**Plan 供应商核查**

- 生产所有启用渠道的上游 base URL 相同；该型号只有渠道 69 的 key 在 `/v1/models` 中声明，其他渠道 key 的模型列表没有该型号。
- 克隆现有渠道或加同 upstream 的候选不会解决 `MODEL_DISABLED`；需要供应商恢复、另一个可用 key/base URL，或明确改用同族可用型号。当前未做生产渠道新增。

### 10.19 2026-12-01 生产部署与真实调用记录

**部署**

- PR #3 合并到 `harness-api`（merge commit `558fb59e4`）；合并后 Package run `46665953820` 通过（后端、前端、三平台打包）。
- 生产镜像 `ghcr.io/uskyu/new-api:harness-api-20261201-558fb59`，digest `sha256:0d28af699d78f2221da2df3f542de4a1e65d4f72279e8ba0c85a1621aaafa752`。
- 公网 `/api/status` 返回 200，版本头 `harness-api-20261201-558fb59`，容器 healthy；媒体账本 options 在重启后保持开启。

**真实 Wan3 任务**

- 使用临时生产 token（测试后删除，id 500）提交 `wan3-480p-second-1` 4 秒任务：`task_DI4vulsjmPKQe8DmqYK9kjPvkqvMvp1c`，渠道 81，SUCCESS 100%，quota 80000。
- B3 settlement 16369：`settled`，`base_amount=0.16`、`total_amount=0.16 USD`。
- 产物：GET 200 `video/mp4`、888649 bytes；HEAD 200；Range `bytes=0-99` 返回 206，Content-Range `bytes 0-99/888649`，文件头 `ftypisom`。
- 该任务验证了当前部署的异步任务提交、轮询、结算和内容代理正常。

**A3 旧型号清理（2026-12-02）**

- 从渠道 69 的 `models` 移除 `seedance2-fast-720p-once-1`，删除该渠道对应 Ability，并在渠道 settings 写入 `upstream_model_update_ignored_models=["seedance2-fast-720p-once-1"]`。
- 渠道 69 其他 8 个 Plan 模型保持；Plan 池 enabled Ability 并集由 17 变为 16，其他渠道未变。
- 预期 A3 Plan 16 / Video 50 / 总数 106；`/api/pricing` 仍为 108，A3 HTTP 目录、`catalog_version`、ETag/304 由 Harness JWT 复测确认。
- 变更前备份：`/opt/new-api/seedance720-cleanup-20261202/backup-channels-abilities-20261201T161032Z.sql`；下一次上游同步后 `upstream_model_update_last_check_time` 已更新，渠道 69 的 models 仍为 8 个，停用型号未回弹；Plan enabled Ability 并集 16。

**本轮未能完整实测的项**

- TA B1 新任务：当前 A3/价格表已无 TA token 异步型号（历史 token 规格已下架），无法用新任务复现实测；PR 回归测试覆盖 40594-token 路径，真实新任务验收需恢复受控型号或使用 mock。
- Wan3 502 新样本：本次未稳定复现上游 502；生产日志中已有 `e9ad7fd3...` 的 502/upstream_unavailable 样本，PR 回归测试覆盖 5xx 输出，真实 Harness JWT 复测待 Harness 侧执行。
- P1-A2 媒体 B1/B3：开关和白名单已开启，但没有 Harness 真实 JWT，未产生命中白名单媒体的新请求；不能把旧账本当作验证结果。
- A3 旧 720P：已于 2026-12-02 从渠道 69 清理，见本节上方记录；HTTP 目录/ETag 仍待 Harness JWT。
- 下载 502/410：本次新 Wan3 产物可正常取回；历史下载失效仍属于上游产物生命周期，需确认保留期。

### 10.20 v1.25 供应增量维护（2026-12-03）

**Flash once-2 参数**

- `seedance2.5-flash-480p-once-2` / `seedance2.5-flash-720p-once-2` 增加 `maxVideos: 0`；`seedance2.5-flash-720p-second-2` 原本已经是 0，不再改动。
- 定向测试覆盖：两款 once-2 传 `reference_video` 返回校验错误；正常文生和参考图片仍可解析。
- 代码提交 `f0930f85f`；Package run `47071612456` 通过；生产镜像 `harness-api-20261203-f0930f8` 已部署（digest `sha256:2f2dee814514bd6dbec18f98c68828fa52698fa5524c45f908fd0e9803786fcd`），版本头确认、容器 healthy。
- 生产实测：临时 token（测试后删除，id 511）向 `seedance2.5-flash-480p-once-2` 提交带 `reference_video` 的请求，返回 400 `invalid_request`（`video_with_roles supports at most 0 items`），未创建 task；正常请求路径未受影响。

**C03 暂停模型隔离**

- 依据 v1.25 文档明确点名，隔离 `seedance2.5-flash-720p-second-2`：从渠道 68 `models` 移除、删除 Ability、写入 `upstream_model_update_ignored_models`；渠道 68 其他模型保留。
- 同步周期后 settings 检查时间已更新，模型未回弹；Video enabled Ability 并集 51→50，Plan 16，A3 预计总数 106。
- 备份：`/opt/new-api/seedance-flash720-cleanup-20261203/backup-channels-abilities-20261203T085627Z.sql`。
- 其他四款暂停规格尚未拿到最新版线路明细，本轮未动。

**参考秒审计（已确认实际少计）**

- 2026-12-03 真实测试：`seedance2-480p-second-3`，生成 5 秒，参考视频实际时长 5.055 秒；任务 `task_RJla1RoYpDdQ7Xc46dqS4455MsVuAqHG`，渠道 68，SUCCESS 100%。
- 上游完成 `tasks.data` 没有 `usage`；网关 `billing_context.tiered_snapshot.usage_facts` 为 `seconds=5, input_seconds=5, output_seconds=5, reference_seconds=5`，即请求估算值。
- 网关 settlement 16466：`settled`，`base_amount=0.70`、`total_amount=0.70 USD`；按 v1.25 实际 11 计费秒 × USD 0.07 应为 USD 0.77，**少计约 USD 0.07**。
- 产物 GET 200 `video/mp4`，1,133,317 bytes；临时 token 512 已删除。
- 该任务使用普通 API Key，因此没有 Harness B1/B3 事件；结论来自任务 billing facts 与 settlement 记录。真实 Harness JWT 的 B1/B3 仍需另测。

**参考秒修复（已实施并生产验证）**

- 采用方案 1：提交前在网关侧下载并解析参考视频容器时长，实测值写入
  `usage_facts.reference_seconds` 与 `input_seconds`，同时用于预扣和最终结算；
  不以请求 `seconds` 静默替代。量测失败直接拒绝，不建任务、不调用上游、不扣费。
- 保护边界：仅公开 HTTP/HTTPS MP4；经 SSRF 防护客户端下载并校验重定向；
  单 URL 上限 100MiB；最多 10 段；单段超时 30 秒；总量测预算 60 秒。
  失败返回 400 `plugin_usage_invalid`，且发生在预扣费与任务落库之前。
- B1 来源：服务端实测的参考秒标记为 `observed`；未实测的提交侧数值仍为
  `estimated`，显式零仍为 `request`。B3 表达式读取实测后的用量事实。
- 范围限制：仅对 usage facts 中为正的 `reference_seconds` 生效；未改全局计费
  公式、未改历史账本、未扩大 P1-B。当前生产只有 `supplyvideo` 的按秒参考模型
  产生该事实。
- 代码提交 `14cc1e363`（`service/media_probe.go`、任务插件 usage facts 接线、
  B1 source 与回归测试）；本地定向/整包测试、`go build ./...` 通过；CI
  `47086615845` 前后端全绿。
- 生产镜像 `harness-api-20261203-14cc1e3`（digest
  `sha256:a26ff6de46d4a904bcb69f7d4d77901e696341ec71dc0c82d3202c4d04349bdb`），
  2026-12-03 部署，容器 healthy，`/api/status` 200 且版本头确认；部署前
  compose 备份在 `/opt/new-api/backups/refseconds-20261203T103754Z/`。
- 2026-12-03 真实付费复测：`seedance2-480p-second-3`，生成 5 秒，公开参考视频
  实际 5.7585 秒；任务 `task_CQTs3F34vSH3ydj0qDzDsmho4KsdlUJR`，渠道 68，
  SUCCESS。任务与消费日志 `101105` 的 `usage_facts` 为
  `seconds=5, reference_seconds=5.759, output_seconds=5, input_seconds=5.759`；
  预扣/结算额度 `385000`，即 ceil(5 + 5.759) × USD 0.07 = USD 0.77，用户余额
  实际减少 `385000`；产物 GET 200 `video/mp4`、1,664,881 bytes，文件头为 MP4。
- 失败路径生产验证：用不可达/缺失参考 URL 提交，返回 400
  `plugin_usage_invalid`（`reference video returned HTTP 403`）；用户额度前后不变、
  `consume_logs=0`、任务表无该 token 记录，确认未预扣、未建任务、未调用上游。
  临时 token `514` 已删除。
- 测试用临时 token `513` 已删除，临时状态/产物文件已清理；本轮实际费用
  USD 0.77，低于批准的 USD 1 上限。
- 该测试走普通 API Key，`media_facts` 为空（本轮未开该 subject 的媒体账本），
  因此 B1/B3 真实事件仍须用 Harness JWT 另测；本轮已验证提交侧事实、预扣和
  实际扣费金额。

**GPT 6.2 双线路**

- 生产渠道 76（OpenAI官方直连）和 77（Open号池1）均有 `gpt-6.2-sol` / `gpt-6.2-astra` Ability。
- GroupRatio：OpenAI官方直连 0.45、Open号池1 0.38；计费表达式已包含 Astra `cc12h` 12 小时缓存变量及 standard/long 档位，未发现重复乘倍率；本轮未改配置。

**Nano Banana**

- 文档已有十种比例与尺寸表；本轮未做付费生成抽测，未修改图片接口。

### 10.21 GW-001～GW-009 整改与生产部署（2026-12-09）

- 代码 `8f3223ff1` 已合入 `harness-api`；CI `48271119189`、Image `48271056483` 通过，
  镜像 `harness-api-20261209-8f3223f`（digest
  `sha256:4fe9c626948790bbf239fa00f9ee11900b8b1de465b11bd590ea24ce4ea2fca8`）
  已部署，容器 healthy，`/api/status` 200。
- 部署前备份：`/opt/new-api/backups/gw-pass-20261209T093341Z`。
- 媒体账本生产白名单更新为：
  `Nano Banana 2.1 1K,seedance2-480p-second-1,seedance2.5-flash-480p-once-2,seedance2-480p-second`；
  仅影响新请求，历史任务已冻结。
- 代码修复：Harness 上游 5xx/524 状态归一化；Responses 缺失终态补
  `response.failed` 且不再判成功；Harness Request/Run ID 在任务首次 Insert 前写入
  `private_data.execution`，退款结果写持久审计日志；GPT-6.2 参数规则补丁；
  DeepSeek/Kimi/Moonshot 输出字段兼容（含 `pass_through_body_enabled` 透传路径
  只改写 token 字段）；`GET /v1/models` 无凭据 `GATEWAY_UNAUTHORIZED`；B1 成片
  时长 `observed` 探针。
- 生产验证：公网无凭据 `/v1/models` 返回 401 `GATEWAY_UNAUTHORIZED`；有效普通
  API Key 返回 200；无效 Key 保持旧 401 空 code。
- 真实上游请求已成功：`deepseek-flash` 仅传 `max_completion_tokens=8` 返回 200、
  finish=length、completion_tokens=8；`max_tokens=8` 对照同样截断。`gpt-6.2-sol`
  Chat/Responses/流式均 200，流式收到 `response.completed`。GPT Responses 的
  `max_output_tokens=16` 被上游忽略（网关 856 tokens，直连供应商复现 314 tokens），
  属上游行为。
- 历史核账：GW-001 四笔同步生图均为 trusted without pre-consume，无网关实际预扣；
  GW-002 Astra 请求 B1/B3 已存在，Harness ID `73a5e7d6-...`，B3 USD 1.559142；
  GW-003 六笔无 task/ledger/消费记录，12-08 两笔因旧型号无可用渠道直接拒绝，
  11-24 24 条错误日志 quota 全 0；供应商受理与退款流水仍需供应商确认。
- 真实 Harness JWT 的 A3/ETag/304、P1-A2 B1/B3 及供应商 CDN 成片探针仍待复测。
