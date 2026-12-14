# quotasim — v0.1 项目规格

> **定位**：不是用量报表，而是 **AI 订阅套餐的决策模拟器**。
> 回答“按我的用量，Go $10 够不够？要不要上 Go Plus？日常/疑难各用哪个模型最划算？”
>
> **Slogan**：Simulate your AI plan before you pay for it.
>
> **v0.1 边界**：OpenCode Go / Go Plus / Console PAYG + 31 个 Go chat 模型 + 单源质量分（质量证据由用户本地提供，仓库不分发第三方质量数据）。
> Ollama、年付、payg overflow、多源质量、Go Teams 是 v0.2。README 和 `--help` 必须写清这些不答。

领域术语以 [`CONTEXT.md`](./CONTEXT.md) 为准；架构决定见 [`docs/adr/`](./docs/adr/)。

---

## 1. 核心问题

1. 按我的 workload，Go $10 够不够？瓶颈是月池、5h 还是 weekly？
2. Go Plus $40 值不值？对同一 workload，它的“单位额度”是否反而更贵？
3. 日常任务、疑难任务各用哪个模型？在质量门槛内，谁的实际烧池最低？
4. 哪些模型/套餐是陷阱？
   - 同价但额度分母小（GLM-5.4 vs GLM-5.3）
   - 单价低但烧池高（Step 5 vs GLM-5.3）
   - Go Plus 单位额度更贵
   - 被完全支配的模型（Kimi K3 vs K3.1 Pro）
   - 免费/促销/训练数据模型
5. 在我的时区和工作时段下，DeepSeek 的 2× 峰值价会不会改变日常模型的选择？

## 2. 非目标（v0.1 明确不做）

- 不解析 agent 日志；不导入 ccusage/OpenCode usage（v0.2）。
- 不做 Web UI、账号、云同步；纯本地 CLI。
- 不内置“模型智力排名”作为真理；质量分来自 benchmark，带 benchmark/version/variant/harness/source/date。
- 不在 v0.1 使用 BenchLM 数据；BenchLM 作为 v0.2 多源质量证据提供方（ADR-0017）。
- 不在仓库内嵌入或分发第三方 benchmark 质量分数；v0.1 的质量证据由用户本地 `quality.yaml` 提供（ADR-0018）。
- 不在运行时抓取价格；v0.1 不包含 `catalog-sync` / live drift CI，使用人工 review 的嵌入快照 + `--catalog`；`catalog-sync` 推到 v0.1.1/v0.2。
- 不做 Ollama Pro/Max、年付/3/6/12 月 term、payg overflow、Go Teams、多套餐 portfolio（v0.2）。
- 不做 decision/embedding 模型（它们的 task shape 与 coding chat 不同）。
- 不做 `simulate`、`whatif`、`import` 独立命令（v0.2）。

## 3. 领域模型

完整定义见 `CONTEXT.md`，这里只列计算相关的骨架：

```
Plan ──< Offering >── Model
  │         │
  │         └── Price schedule, Allowance
  └── Meter (limits) + Overage policy

Workload ──< Task type ──> Quality floor
    │            │
    │            └── Token profile, monthly count
    ├── Time profile (timezone + active hours)
    └── Peak scenario (optional 5h/week window counts)

Setup = one Plan + one assignment of every Task type to an Offering under that Plan
```

关键区分：

- **Model ≠ Offering**：同一个模型在 Go、Go Plus、Console PAYG 下是三个 offering，价格/额度/窗口不同。
- **List cost / Burn / Effective cost / Actual cost** 是四个不同口径，不能混用。
- **Fit / Blocked**：`Fit` 是已检查的 limit 都没超；没有 peak scenario 时 window fit 为 `unknown`，不能声称无条件 fit。`Blocked` 是超了且 `overage: block`。v0.1 没有 payg overflow，subscription 超限就是 blocked；PAYG 没有 meter，但不保证有 eligible offering。
- **Quality floor**：任务类型接受的最低 band；不是模型名单。

## 4. 计算

### 4.1 时间加权 list cost

每个 offering 存一个 **price schedule**：base token prices + UTC 窗口的 multiplier。

workload 存 **time profile**：`timezone` + `active_hours`（默认工作日 09–18，从 `init` 生成）。

引擎把 active hours 按周投影到 UTC，计算每个 price window 的重叠比例 `share_w`，然后：

```
share_base + Σ share_w = 1
effective_multiplier = share_base × 1 + Σ share_w × multiplier_w
list_cost(task) = ( input_uncached × input_price
                  + input_cached   × cache_read_price
                  + output         × output_price )
                  / 1,000,000 × effective_multiplier
```

其中 `input_uncached = input_tokens × (1 - cache_hit_rate)`，`input_cached = input_tokens × cache_hit_rate`。`share_w` 必须覆盖整个 active profile：price windows 与隐式 1× base 共同构成一个 partition，`share_base + Σ share_w = 1`；windows 不允许重叠或留空洞。时间画像按一个明确的 reference week（固定为 2026-12-14 周，周一锚点）投影；DST、跨午夜按 IANA zone 处理，测试用固定 offset 或显式 summer/winter case。

v0.1 假设 multiplier 作用于该 offering 的全部 token 价格；如果未来某模型对 input/output 使用不同 multiplier，再扩展 price schedule。v0.1 不单独建模 cache write：未命中缓存的 input 部分按 input price 计。对当前 31 个 Go chat 模型，cache write 要么不存在，要么等于 input price；v0.2 再支持 `cache_write` 和 `cache_write_rate`。

示例：Go 的 DeepSeek V4.1 Flash 在周一至周五 01:00–04:00、06:00–10:00 UTC 有 2× multiplier；其他时间 1×。`list_cost` 必须按 time profile 加权，不能只用 base price。

### 4.2 Burn 与 Fit

```
burn_fraction(task) = list_cost(task) / allowance
burn_pct(task) = 100 × burn_fraction(task)
monthly_burn_pct = Σ_tasks per_month × burn_pct(task)
peak_burn_pct(window) = Σ_tasks peak_count(window) × burn_pct(task)
effective_cost(task) = plan_price × burn_fraction(task)
payg_actual_month = Σ_tasks per_month × list_cost(task)
```

`allowance` 是该 offering 在该 plan 下的额度分母（USD）。Go 的每个模型分母不同（DeepSeek $100、Kimi $60、GLM-5.3 $200 等）；Go Plus 用另一套分母。

`limit` 是月额度的百分比：Go/Plus 为 5h 20%、7d 50%、30d 100%。

- `monthly_fit` = `monthly_burn_pct ≤ 100%`。
- `window_fit` = 若提供 peaks：`peak_burn_pct(5h) ≤ 20%` 且 `peak_burn_pct(week) ≤ 50%`；否则 `unknown`。
- `fit` = `yes`（monthly 和已检查的 window 都过）；`no`（任一已检查 limit 失败，或 blocked）；`unknown`（monthly 过，但没提供 peaks，window 未检查）。
- `bottleneck` = 已检查 limit 中 `burn_pct / limit_pct` 最大者；没有 peaks 时写 `monthly only (tightest checked limit)`。
- **Peak 是估计**：`peak_burn_pct` 用的是 workload 平均 time-weighted list cost；v0.1 不建模 peak-specific pricing。输出必须标 “count-only, average-priced estimate”。§4.5 的 greedy 最优性依赖这个假设；若以后按窗口单独计价，需要重新做 assignment 优化。
- `peaks` 的每类次数必须 ≤ `per_month`；不可能的场景（例如 monthly hard 25、5h hard 40）是校验错误。

**Window capacity**：对单一任务类型，

```
capacity(window) = floor(limit_pct/100 × allowance / list_cost_per_task)
```

仅对 metered offering 计算；`allowance: null` 的 unmetered/promo offering 没有容量；`list_cost=0` 且 allowance>0 时容量为 `∞` 并显式显示。混合任务时，输出每类任务的单独容量，并给一个“按你的峰值比例”的混合检查；不要假装知道峰值频率。

v0.1 的时间简化：月度按代表性 30 天；weekly 按 UTC 周一 00:00 重置；5h 使用 peak scenario 的最忙 5h 块，不建模“首次使用后 5 小时”的锚点；不建模账单周期起始日；月度任务假设均匀分布在 active hours 上用于价格加权。这些假设必须在 `--explain` 和 README 里写清。

### 4.3 四种成本口径

| 口径 | 公式 | 用途 |
|---|---|---|
| **List cost** | 4.1 | 透明展示、跨额度比较的输入 |
| **Burn** | `burn_fraction = list_cost / allowance`；展示 `burn_pct = 100 × burn_fraction` | 套餐内优化目标、“够不够” |
| **Effective cost** | `plan_price × burn_fraction`（满池折算） | 跨套餐比单位成本，不是账单 |
| **Actual cost** | subscription: `plan_price`；PAYG: `Σ per_month × list_cost` | 账单/推荐排序 |

v0.1 用两条推荐线（规则 A）：

- `recommended_subscription`：在 `fit=yes` 的 subscription 中取 actual cost 最低；没有 `fit=yes` 时，在 `fit=unknown`（月度 fit、window 未检查）中取最低并警告；再没有则为 `null`。Tie：total burn 低者，然后 plan id。
- `cheapest_overall`：在 `fit=yes` 的 setup 和可行的 PAYG setup 中取 actual cost 最低；Tie：subscription 优先，然后 plan id。
- verdict 同时打印两者：“Cheapest point estimate: `<plan>` $X; cheapest fitting subscription: `<plan>` $Y.” 人类主推荐是 `recommended_subscription`（非 null 时）；否则是 `cheapest_overall` 并警告。
- 没有任何可行 setup（包括 PAYG 没有 eligible Console offering）时：`recommended_subscription=null`、`cheapest_overall=null`，退出码 2，仍打印表格/JSON。

PAYG 没有 meter/allowance：`burn` 显示 `—`，`effective cost = list cost`，`actual cost = Σ per_month × list_cost`。PAYG 不是“永远有解”：它需要每个 task 都有 eligible 的 Console offering；catalog 缺匹配或质量不合格时该 setup 不可行。

### 4.4 质量资格

v0.1 只支持单一 benchmark 契约 **Artificial Analysis Coding Agent Index v2.1** 格式（`aa-coding-agent@2.1`）；质量证据由用户本地提供：默认 `~/.config/quotasim/quality.yaml`，`--quality FILE` 可覆盖。**仓库不分发任何第三方质量分数（ADR-0018）**；默认文件缺失时所有模型按 unrated 处理并 warning（可用 `--allow-unrated`）；显式 `--quality` 路径缺失或非法为配置错误。

- 每个模型/offering 存**一条 selected** quality evidence（benchmark、version、variant、harness、score 0–100、source、source_url、measured_at），并可有 optional alternates。`selected: true` 必须恰好一条；选择规则：variant 精确匹配优先，其次 OpenCode harness，否则一条经过 review 的独立记录；**禁止静默取最大值**。`harness` 必须记录，输出标注“分数来自 X harness，不一定是 OpenCode”。
- evidence 增加 `match: exact | unknown | mismatch` 和 benchmark 侧 `variant`。`unknown` / `mismatch` 一律按 `unrated` 处理；不能把 `Step 5 Preview` 的分数继承给 Go 的 `step-5`。
- band 按 score 冻结，且必须 ordered/gapless、覆盖 0–100：
  - `frontier`: ≥55
  - `strong`: ≥45
  - `standard`: ≥30
  - `basic`: ≥0（<30）
- task type 声明 `quality_floor`（daily 默认 `standard`，hard 默认 `strong`）。
- **Eligible set** = 质量 band ≥ floor、`match=exact`、且不是 promo/training 过滤项的 offering。
- **Unrated** = 没有该 benchmark 的 selected exact evidence：默认不参与自动分配；`--all` 可见，`--allow-unrated` 可强制加入并标记。
- **Promo / Train-on-data / unmetered**：promo / train_on_data 默认不参与；`--include-free` / `--allow-training` 只让它们可见。`allowance_usd: null` 的 unmetered promo 即使可见也不参与自动分配（不能算 burn）。
- **Quality sensitivity**：对每个 task × plan 输出“最便宜的 excluded 候选”、原因（below floor / unrated / promo / training / unmetered）、以及成本差。文案写“selected model costs X× as much”或“burn is X× higher”，不要写“X× cheaper”，也不要暗示订阅账单省了钱。
- v0.1 的 bands 默认值可在用户本地 `quality.yaml` 调整；本地文件缺失时使用冻结默认 bands；golden test 固定当前值。v0.2 支持多 benchmark `any_of`、vendor/user evidence。

### 4.5 任务分配

对每个 plan（Go / Go Plus / Console PAYG）：

1. 对每个 task type，从 eligible set 中选 **burn_fraction 最低** 的 offering。
2. 同一 plan 内，总 burn 是各项之和，所以逐任务取最小就是全局最优；不需要组合搜索。这个证明依赖 §4.2 的“peaks 用同一个平均 time-weighted list cost”假设；若未来按窗口单独计价，必须重新做联合优化。
3. 若 burn 相同，依次按：更高 quality band、更低 list cost、更短模型名、offering id 排序（保证可复现）。
4. 若某 task type 没有 eligible offering，该 setup 标记为 “no eligible model”，不参与推荐。

PAYG 没有 allowance，优化目标改为 **list cost 最低**（质量门槛相同）；tie 按模型名、offering id。PAYG 只有在每个 task 都有 eligible Console offering 时才可行。

### 4.6 陷阱检测（v0.1 输出的一部分）

陷阱 warning 扫描 catalog 中的所有 offering（包括 unrated/被过滤的），但自动分配只用 eligible set。

- **Same price, lower allowance**：完整 token price schedule（含 windows）相同、allowance 比值 ≤ 0.5（GLM-5.4 vs GLM-5.3，13.3×）。只看 base price 不够。
- **Sticker vs burn**：同一 plan、同一 task profile 下，list cost 更低但 burn_fraction 更高（Step 5 vs GLM-5.3，hard 任务 0.20% vs 0.094%）。
- **Dominated offering**：同一 plan 内，另一个 offering 的 time-weighted list cost 在每个 task profile 上都 ≤ 它、allowance ≥ 它、quality band ≥ 它（或两者都 unrated）。标记“被支配”，但不自动删除。
- **Go Plus unit value**：`unit_allowance = allowance / plan_price`；若 Plus 的 unit_allowance < Go，标记“Plus 单位额度更贵”。DeepSeek/Kimi/GLM/Hy4 flash/MiMo flash 等是 2× 额度换 4× 价格；MiniMax M4/Hy4/LongCat 是 4× 换 4×；Step 5/GLM-5.3-Flash 是 3× 换 4×。
- **Promo / training / unmetered**：标 flag，默认排除，输出原因。
- **Quality sensitivity**：见 4.4。

### 4.7 v0.1 不计算

- 年付/term 的总成本与提前退出损失（v0.2）。
- Go Use balance / Ollama top-up / fallback overflow（v0.2）。
- Ollama 的 dollar pool 与 off-peak（v0.2）。
- 多套餐 portfolio（v0.2）。
- 实际使用量/按天推进（v0.2）。

## 5. 数据模型与 catalog

### 5.1 目录结构

```
catalog/
  embed.go              # package catalog; //go:embed *.yaml
  plans.yaml            # Go / Go Plus / Console PAYG
  models.yaml           # 31 个 Go chat 模型
  offerings.go.yaml     # Go / Go Plus offerings
  offerings.console.yaml# Console PAYG offerings
schema/
  embed.go              # package schema; //go:embed *.json
  plans.schema.json
  models.schema.json
  offerings.schema.json
  quality.schema.json
  workload.schema.json
```

`embed.go` 必须和它要嵌入的文件在同一目录；`go:embed` 不允许 `../`。因此 `catalog/embed.go` 与 `schema/embed.go` 各自成包，`internal/catalog` 只负责加载/校验。v0.1 的 catalog 是**提交进仓库、人工 review 的价格/额度/模型快照**，不是 build 时生成；`--catalog DIR` 可覆盖。运行时不联网。`catalog/` 不包含质量数据；用户本地质量证据文件（格式见 `quality.schema.json`，§5.5）位于默认 `~/.config/quotasim/quality.yaml` 或由 `--quality FILE` 指定。

### 5.2 plans.yaml

```yaml
plans:
  - id: opencode-go
    name: OpenCode Go
    vendor: OpenCode
    price_usd_month: 10
    meter:
      limits:
        - { span: 5h,  limit_pct: 20 }
        - { span: 7d,  limit_pct: 50 }
        - { span: 30d, limit_pct: 100 }
    overage: block
    source_url: https://opencode.ai/docs/console/go/
    verified_at: 2026-12-14

  - id: opencode-go-plus
    name: OpenCode Go Plus
    vendor: OpenCode
    price_usd_month: 40
    meter:
      limits:
        - { span: 5h,  limit_pct: 20 }
        - { span: 7d,  limit_pct: 50 }
        - { span: 30d, limit_pct: 100 }
    overage: block
    source_url: https://opencode.ai/docs/console/go/
    verified_at: 2026-12-14

  - id: opencode-console
    name: OpenCode Console (PAYG)
    vendor: OpenCode
    price_usd_month: 0
    meter: null
    overage: payg
    source_url: https://opencode.ai/docs/console/models/
    verified_at: 2026-12-14
```

v0.1 的 `overage` 只有 `block`（subscription）和 `payg`（Console；无 meter）。`fallback` 字段留给 v0.2。

### 5.3 models.yaml

每个模型：`id`、`name`、`vendor`、`context`、`open_weights`、`family`、`release_date`。promo / train_on_data / contributor / peak2x 都是 **offering** 属性，不放在 model 上；`peak2x` 从 price windows 派生，不单独存。

```yaml
models:
  - id: deepseek-v4.1-flash
    name: DeepSeek V4.1 Flash
    vendor: DeepSeek
    context: 1000000
    open_weights: true
    family: deepseek-flash
    release_date: 2026-10-17
```

31 个模型见附录 A。decision/embedding 6 个模型不进入 `models.yaml`；在 README 的“not covered”里列出。

### 5.4 offerings

v0.1 是提交进仓库、人工 review 的快照，一个 `(model, plan)` 一条：

```yaml
offerings:
  - id: opencode-go/deepseek-v4.1-flash
    model: deepseek-v4.1-flash
    plan: opencode-go
    provider: opencode
    provider_model_id: deepseek-v4.1-flash
    variant: deepseek-v4.1-flash-1017
    price_schedule:
      base:
        input: 0.15
        cache_read: 0.003
        output: 0.60
      windows:
        - days: [mon, tue, wed, thu, fri]
          start: "01:00"
          end: "04:00"
          multiplier: 2.0
        - days: [mon, tue, wed, thu, fri]
          start: "06:00"
          end: "10:00"
          multiplier: 2.0
    allowance_usd: 100
    promo: false
    train_on_data: false
    contributor: false
    source_url: https://opencode.ai/inference/go/v1/models
    verified_at: 2026-12-14
    effective_until: null
    notes: "2026-12-14 snapshot; peak hours are UTC weekdays."
```

- `provider` / `provider_model_id` / `variant` 必须与 quality evidence 的 `variant` 形成显式 `exact|unknown|mismatch` 映射；`unknown`/`mismatch` 按 unrated 处理。
- Go / Go Plus：`allowance_usd` 来自 API 的 `go.monthly_usage.go` / `go-plus`。Console PAYG：`allowance_usd: null`，没有 meter。
- **allowance 语义**：metered subscription 用正数；PAYG 或 unmetered/promo 用 `null`。`null` + plan 有 meter = 不能 burn-rank；`--include-free` 只让它可见，不自动分配。Appendix 的 `-` 表示 null/unmetered，不是 0。
- `promo` / `train_on_data` / `contributor` 是 offering 属性；`--include-free` / `--allow-training` 只控制可见性，不自动让它们参与主推荐。
- `price_schedule.windows` 从 API 的 `cost.multipliers` 生成；没有 multiplier 就是空数组；windows 不允许重叠。
- `effective_until` 只用于限时价格/免费；免费模型填 `null` 并在 `notes` 写“limited-time free; expiry not published”，输出时警告。
- 每条价格必须有 `source_url` + `verified_at`；`verified_at` 超过 30 天时 `compare`/`rank` 警告。
- 零 list cost + 正 allowance：burn=0、effective=0、capacity=`∞`，显式显示；unmetered（allowance null）没有容量。

### 5.5 quality.yaml（用户本地文件，仓库不分发）

仓库不提交或嵌入生产质量证据；用户通过默认 `~/.config/quotasim/quality.yaml` 或 `--quality FILE` 提供本地质量文件。格式沿用 `schema/quality.schema.json`（`aa-coding-agent@2.1` 契约）；仓库只附带 schema、测试用 frozen fixture（合成/示例值）与加载校验代码。用户须自行确保本地质量数据的使用/存储符合其来源条款。以下为格式示例：

```yaml
benchmark:
  id: aa-coding-agent
  version: "2.1"
  source_url: https://artificialanalysis.ai/agents/coding-agents
  measured_at: 2026-12-12

bands:
  - { id: frontier, min: 55 }
  - { id: strong,   min: 45 }
  - { id: standard, min: 30 }
  - { id: basic,    min: 0 }

evidence:
  kimi-k3.1-pro:
    - variant: Kimi K3.1 Pro
      benchmark_model_id: kimi-3-1-pro
      harness: kimi-code-cli
      score: 48.6
      source: independent
      source_url: https://artificialanalysis.ai/agents/coding-agents
      measured_at: 2026-12-12
      match: exact
      selected: true
  glm-5.3:
    - variant: GLM-5.3
      benchmark_model_id: glm-5-3
      harness: opencode
      score: 40.1
      source: independent
      source_url: https://artificialanalysis.ai/agents/coding-agents
      measured_at: 2026-12-12
      match: exact
      selected: true
  deepseek-v4.1-flash:
    - variant: DeepSeek V4.1 Flash 1017
      benchmark_model_id: deepseek-v4-1-flash
      harness: deepseek-harness
      score: 36.8
      source: independent
      source_url: https://artificialanalysis.ai/agents/coding-agents
      measured_at: 2026-12-12
      match: exact
      selected: true
  # ... 只列有分的模型；没有条目的模型 = unrated
```

- 本地质量文件由用户提供；仓库不提供该文件。v0.1 的 `source` 只有 `independent`；`--allow-vendor` 是 v0.2。
- **每个模型/offering 恰好一条 `selected: true`**。选择规则：`match=exact` 优先；同分下 OpenCode harness 优先；否则一条经过 review 的独立记录。禁止静默取最大值；alternates 可保留但不参与 eligibility。
- `match: exact | unknown | mismatch`；`unknown`/`mismatch` 一律按 `unrated` 处理。`variant` 记录 benchmark 侧的模型名，`benchmark_model_id` 记录来源侧 ID；offering 的 `variant`/`provider_model_id` 必须能映射到它。
- score 必须在 0–100；bands 必须 ordered/gapless，`basic.min=0`，第一个 band 覆盖最低分，不能有 gap/overlap。
- **变体钉死**：Go 的 `step-5` 在 BenchLM 有 `Step 5`（Estimated，Coding 无分）和 `Step 5 Preview`（Supported，Coding 78）两个变体；AA 的 35.8 是 Preview。若 Go offering 的 variant 不能确认是 Preview，标 `match: mismatch`，按 `unrated` 处理，不能继承 35.8。GLM-5.4、MiniMax M4、Hy4 flash 等没有 selected exact AA 证据的模型同样按 unrated 处理。
- 输出标注 selected evidence 的 harness：“score measured in X; may differ from OpenCode”。

### 5.6 workload.yaml

```yaml
version: 1

time_profile:
  timezone: Etc/GMT+7   # fixed-offset golden fixture (UTC−7); init uses the system IANA zone
  active_hours:
    - { days: [mon, tue, wed, thu, fri], start: "09:00", end: "18:00" }

tasks:
  - name: daily
    per_month: 300
    input_tokens: 40000
    output_tokens: 6000
    cache_hit_rate: 0.7
    quality_floor: standard
  - name: hard
    per_month: 25
    input_tokens: 120000
    output_tokens: 20000
    cache_hit_rate: 0.5
    quality_floor: strong

quality:
  benchmark: aa-coding-agent@2.1
  accept_sources: [independent]

# optional
peaks:
  five_hours: { daily: 12, hard: 2 }
  week:       { daily: 90, hard: 8 }
```

`time_profile` 默认从系统时区取；`init` 写工作日 09–18。用户可以加多个 active interval；引擎按周投影并计算 price window 的 share。`active_hours` 的 `start` 为 inclusive，`end` 为 exclusive。`Etc/GMT+7` 是固定 UTC−7 的 golden fixture；`init` 必须验证系统时区是有效 IANA zone，否则提示或回退 UTC；Windows 构建 import `time/tzdata`。`America/Vancouver` 的时区规则随 `time/tzdata` 变化（当前 tzdata 中 2026-12-14 已是 MST UTC−7，不能假设 UTC−8）；DST 用单独的 summer/winter case 测：固定 `2025-07-14`（PDT UTC−7）与 `2025-12-15`（PST UTC−8），不与 UTC−7 golden 数字混用。

`peaks` 可选。每类 peak 次数必须 ≤ `per_month`；不可能的场景是校验错误。没有 `peaks` 时 `fit=unknown`（monthly 可 fit，但 5h/weekly 未检查），并输出 window capacity，不能写成无条件 fit。

`init` presets（详见 ADR-0015）：light = 100 daily + 8 hard；typical = 300 + 25；heavy = 800 + 60；token profile 用上面的 daily/hard 值。wizard 的“每工作日任务数”按 **22 工作日/月** 换算；`--preset` 直接用月度计数。`init` 不问 plan，已有 workload 不覆盖除非 `--force`，写文件用原子替换。

### 5.7 Catalog snapshot（v0.1）与 catalog-sync（v0.1.1/v0.2）

**v0.1**：仓库提交一份人工 review 的 31 模型价格/模型快照（`catalog/*.yaml`），包含 Go / Go Plus / Console offerings、price schedule、allowance、variant、`source_url`、`verified_at`；**不包含 quality evidence**（质量证据由用户本地质量文件提供，ADR-0018）。可以用一次性 bootstrap 脚本生成草稿，但该脚本不随 CLI 发布、不进 CI；提交前必须逐项 review。`--catalog DIR` 可覆盖。运行时只读嵌入快照，不联网；`verified_at` 超过 30 天时警告。

**v0.1.1/v0.2 direction**：`cmd/catalog-sync` 从 Go/Console API 生成 offerings，但必须：

1. 用**显式 reviewed alias map** 匹配 Go 与 Console 模型，禁止 normalized-name fuzzy matching；
2. 明确 generated vs manual 文件所有权，非破坏性合并 `notes` / `effective_until`（质量数据不在 catalog 内，由用户本地维护）；
3. 生成稳定排序、原子写入、API response schema 校验；
4. 提供 `--check` 只做 diff；
5. live drift 检查放 scheduled/manual workflow，**不阻塞普通 PR CI**；普通 PR 只跑离线 schema/golden。

## 6. CLI

```
quotasim init    [--preset light|typical|heavy] [--yes] [--force] [--dir DIR]
quotasim compare [--plan go|go-plus|payg] [--json] [--explain]
                 [--include-free] [--allow-training] [--allow-unrated]
                 [--catalog DIR] [--quality FILE] [--config FILE]
quotasim rank    --task hard [--plan go|go-plus|payg] [--all] [--json]
                 [--include-free] [--allow-training] [--allow-unrated]
                 [--catalog DIR] [--quality FILE] [--config FILE]
```

- 默认读 `~/.config/quotasim/workload.yaml`（XDG；Windows 用 `os.UserConfigDir()`）。
- 质量证据默认读 `~/.config/quotasim/quality.yaml`（XDG；Windows 用 `os.UserConfigDir()`）；`--quality FILE` 覆盖显式路径。默认文件缺失：warning，所有模型 unrated（`--allow-unrated` 可强制加入）；显式 `--quality` 路径缺失/不可读/非法：exit 1 配置/数据错误。
- `init` 写默认 workload，并打印下一步：`quotasim compare` 及本地质量证据默认路径提示；已有文件时拒绝覆盖，除非 `--force`；原子写入。
- `compare` 默认比较 Go / Go Plus / Console PAYG；`--plan` 只保留一个。
- `rank` 默认只显示 eligible；`--all` 显示 unrated、promo、training 和被质量门槛排除的模型，并标原因。
- `--json` 输出稳定 schema（见 §6.3）。
- `--explain` 展开每个 task 的 list/burn/effective、price window share、selected quality evidence。
- `--include-free` 只让 promo/unmetered offering 可见；未计量（allowance=null）的 offering 不参与自动分配。`--allow-training` 同理只控制可见性，不自动让 train_on_data 进入主推荐。
- `--help` 和 README 必须列出 v0.1 不答：Ollama、年付、payg overflow、Go Teams、多源质量、catalog-sync；并说明仓库不分发第三方质量数据，需用户本地提供 `quality.yaml`（或使用 `--allow-unrated`）。

### 6.1 输出（compare）

结论在表格上方，按规则 A 同时给出两个口径：

```
Verdict: Cheapest point estimate: Console PAYG $9.95. Cheapest fitting subscription: OpenCode Go $10
(monthly 15.5%, 5h 1.2%; monthly is the tightest checked limit).
```

表格列：

```
PLAN          ACTUAL $/MO  FIT    BOTTLENECK     ASSIGNMENT
OpenCode Go   10           yes    monthly 15.5%  daily=DeepSeek V4.1 Flash, hard=Kimi K3.1 Pro
Go Plus       40           yes    monthly 7.7%   daily=DeepSeek V4.1 Flash, hard=Kimi K3.1 Pro
Console PAYG  9.95         yes    —              daily=DeepSeek V4.1 Flash, hard=Kimi K3.1 Pro
```

- `ACTUAL $/MO`：subscription 是月费；PAYG 是 `Σ per_month × list_cost`（估算用量成本，显示为数字，不写 `usage` 字符串）。
- 以上 sample 由 frozen fixture 生成：时间用固定 UTC−7，Console PAYG 的 token 价格在该 fixture 中等于 Go base prices（只为演示；真实 catalog 以 `offerings.console.yaml` 自己的价格为准）。
- `FIT`：`yes` / `no (blocked)` / `unknown (monthly only)`；没有 peaks 时是 `unknown`，不能写成 `yes`。
- `BOTTLENECK`：已检查 limit 中 `burn_pct / limit_pct` 最大者（“tightest checked limit”）；没有 peak scenario 时写 `monthly only`。
- `ASSIGNMENT`：每个 task type 选中的 offering（模型名）。
- 表后警告：数据过期、unrated 被排除、promo/training/unmetered 被排除、peak 未提供、v0.1 不答项。
- 推荐：`recommended_subscription`（`fit=yes` 中最便宜；没有则 `fit=unknown` 中最便宜并警告；再没有则 null）；`cheapest_overall` 含可行 PAYG。blocked 行保留在表里但只作诊断。
- 没有任何可行 setup：`recommended_subscription=null`、`cheapest_overall=null`，退出码 2，仍打印表格/JSON。
- 排序：先 `fit=yes`、再 `fit=unknown`、最后 `no`；同组按 actual cost，再按 total burn、plan id。PAYG 不参与 total burn tie-break。

### 6.2 输出（rank）

```
TASK hard — quality floor: strong (AA Coding Agent Index 2.1)

MODEL             PLAN   LIST $/TASK  BURN/TASK  EFFECTIVE $/TASK  QUALITY (harness)
Kimi K3.1 Pro     Go     0.332        0.553%     0.0553           strong (kimi-code-cli)
...
```

- 按 `effective cost` 升序；同值按 burn、list cost、模型名、plan id、offering id。
- 表后列出最便宜的 excluded 候选（每个 task × plan）：
  - `Next excluded: MiniMax M3 (unrated) — 0.0456 list, 0.076% burn; selected model costs 7.3× as much.`
  - `Below floor: GLM-5.3 (standard) — 0.188 list, 0.094% burn; selected model costs 5.9× as much; hard requires strong.`
- 文案写“selected model costs X× as much”或“burn is X× higher”，不写“X× cheaper”，不暗示订阅账单省了钱。
- `--all` 增加 `STATUS` 列：`unrated` / `promo` / `train_on_data` / `unmetered` / `below_floor`。

### 6.3 JSON

```json
{
  "schema_version": 1,
  "generated_at": "2026-12-14T00:00:00Z",
  "workload": { "...": "..." },
  "verdict": {
    "recommended_subscription": "opencode-go",
    "recommended_subscription_cost_usd": 10,
    "cheapest_overall": "opencode-console",
    "cheapest_overall_cost_usd": 9.9452,
    "reason": "...",
    "warnings": []
  },
  "setups": [
    {
      "plan": "opencode-go",
      "actual_cost_usd": 10,
      "fit": "yes",
      "fit_scope": "all_checked_limits",
      "monthly_fit": true,
      "window_fit": true,
      "bottleneck": { "window": "30d", "burn_pct": 15.478533, "limit_pct": 100, "ratio": 0.15478533 },
      "assignment": [
        { "task": "daily", "model": "deepseek-v4.1-flash", "offering": "opencode-go/deepseek-v4.1-flash", "list_cost_usd": 0.005484, "burn_pct": 0.005484, "effective_cost_usd": 0.0005484 }
      ]
    }
  ],
  "warnings": []
}
```

字段名/单位冻结；新增字段只能 additive。`--json` 不打印表格/彩色。`recommended_subscription` 与 `cheapest_overall` 可为 `null`；`fit` 为 `yes|no|unknown`；`fit_scope` 为 `all_checked_limits|monthly_only|no_limits|blocked|no_eligible`；`window_fit` 为 `true|false|null`（null = 没有 peaks，未检查）；PAYG 用 `fit=yes`、`fit_scope=no_limits`、`monthly_fit`/`window_fit=null`。内部保留全精度，显示层才四舍五入；浮点比较用 epsilon 或精确有理数，JSON 不提前舍入。

## 7. 校验、错误、警告

- catalog/workload/本地 quality 文件都跑 JSON Schema + 业务校验；PR CI 只跑**离线** schema/golden，不跑 live drift 检查。
- **bounds**：input/output/cache tokens ≥0；prices ≥0；`cache_hit_rate ∈ [0,1]`；`per_month ≥ 0`；peak counts ≥0 且 **≤ `per_month`**；metered allowance > 0；multiplier > 0；active duration > 0；quality score ∈ [0,100]，bands ordered/gapless；price windows 不重叠；active intervals 非空。
- **null / zero**：未知值用 `null`，禁止用 `0` 冒充；cache_read 为 null 时按 input price 计并警告；`allowance_usd: null` 且 plan 有 meter = unmetered，不参与 burn 排名；零 list cost + 正 allowance = burn 0、capacity `∞`；避免除零。
- 默认本地 quality 文件缺失：warning（列出默认路径），全部模型按 unrated 处理并继续运行；显式 `--quality FILE` 缺失/不可读、或 quality 文件 schema/业务校验失败：exit 1 配置/数据错误。
- `verified_at` 超过 30 天：警告“price data may be stale”。
- `effective_until` 已过期：排除该 offering 并警告；为 null 且 `promo`：警告“expiry not published”。
- quality benchmark version 不匹配：错误；v0.1 只接受 `aa-coding-agent@2.1`。
- 每个模型/offering 必须恰好一条 `selected: true`；`match` 为 `unknown`/`mismatch` 或 `variant` 与 offering 的 `variant`/`provider_model_id` 不一致：按 `unrated` 处理并警告；preview/contributor/free 不能继承 base model 分数。
- 没有 eligible model 的 task：该 setup 标记 `no_eligible`，不参与推荐；若包括 PAYG 在内都没有可行 setup：退出码 2，`recommended_subscription=null`、`cheapest_overall=null`，仍打印 JSON/表格。
- 未知 plan/model/task 名称：错误，列出可用值。
- 警告：数据过期、没有 peaks 导致 `fit=unknown`、本地 quality 文件缺失或为空、promo/training/unmetered 被排除、unrated 被排除、harness 不等于 OpenCode。
- 退出码：0 成功；1 配置/数据错误；2 无可行 setup（仍打印 JSON/表格）。

## 8. 黄金测试

固定时钟 `2026-12-14T00:00:00Z`。引擎 golden 用 **frozen math fixture**（`testdata/golden/fixture.yaml`），与生产 catalog snapshot 解耦；fixture 中的 quality evidence 仅用于测试（示例/合成值），不是生产质量快照；catalog snapshot 另有 schema/一致性测试。时间测试用固定 offset（`Etc/GMT+7` / `Etc/GMT-8`），另加 `America/Vancouver` 的 summer/winter DST case。

1. **Units**：synthetic fixture 断言 `/1,000,000`、`burn_fraction` vs `burn_pct`、PAYG actual = `Σ per_month × list_cost`。daily DeepSeek list `0.005484`，hard Kimi `0.332`；Go monthly `15.4785%`，5h `1.1725%`，Go Plus `7.7393%`；PAYG `$9.9452`；verdict `recommended_subscription=opencode-go`，`cheapest_overall=opencode-console`。
2. **GLM-5.4 陷阱**：GLM-5.4 与 GLM-5.3 同价，allowance 15 vs 200；hard burn `1.250667%` vs `0.0938%`，比值 `13.333×`；GLM-5.4 没有 exact AA evidence，按 unrated 只出现在 `--all`/陷阱 warning 中；warning “same price, lower allowance”。
3. **Step 5 vs GLM-5.3**：hard list `$0.12` vs `$0.1876`；burn `0.2000%` vs `0.0938%`；Step 5 的 burn/effective unit cost 是 GLM-5.3 的 `2.1322×`（GLM-5.3 更低）。Step 5 的 AA 35.8 是 `Step 5 Preview`，variant mismatch → unrated；断言它不继承 Preview、不是 hard eligible；文案写 “burn/effective unit cost”，不是 “actual bill cheaper”。
4. **Go Plus 单位额度**：DeepSeek/Kimi/GLM/Hy4 flash/MiMo flash 的 `unit_allowance` 在 Plus 是 Go 的 `0.5×`；MiniMax M4/Hy4/LongCat 是 `1.0×`；Step 5/GLM-5.3-Flash 是 `0.75×`；warning 仅对 <1.0。
5. **Quality band / sensitivity / harness**：GLM-5.3=40.1（OpenCode，standard）、Kimi=48.6（kimi-code-cli，strong）；hard floor=strong → Kimi eligible；Kimi（selected）costs `5.9×` as much as GLM-5.3（below floor），Kimi costs `7.3×` as much as MiniMax M3（unrated，`0.076%` burn）；sensitivity 同时列出两类原因。合成一条 OpenCode 40.1 vs 其他 harness 46 的 evidence，断言 selected OpenCode 记录使模型为 standard，禁止静默取 max。
6. **Time profile / daily assignment**：fixed UTC−7 工作日 09–18 → Go 峰值不重叠，DeepSeek list `$0.005484`、burn `0.005484%`；GLM-5.3-Flash `$0.00564`、burn `0.0094%` → DeepSeek 胜。fixed UTC+8 工作日 09–18 → Go 峰值 share `7/9`、multiplier `16/9`，DeepSeek `$0.009749333`、burn `0.009749%` → GLM-5.3-Flash 略胜。断言两种时区不同 assignment；`America/Vancouver` DST 用固定 `2025-07-14`（PDT UTC−7）与 `2025-12-15`（PST UTC−8）单独测，不混用 UTC−7 golden 数字；winter share_w `4/45`、multiplier `49/45`、DeepSeek list `0.0059714666…`，summer multiplier `1`、list `0.005484`。
7. **Peak window**：独立 fixture：hard `per_month=100`、`five_hours=40`、`week=40`；Kimi monthly `55.333%`，5h `22.133% > 20%`，week `22.133% < 50%` → `fit=no`，bottleneck 5h（ratio `1.10665`）；peaks ≤ per_month。没有 peaks 时 `fit=unknown`（monthly only），Kimi 的 window capacity：5h=36、week=90、month=180；断言不写无条件 fit。
8. **Free/training/unmetered**：promo/train_on_data/unmetered 是 offering flags，默认排除；`--include-free` / `--allow-training` 只控制可见性；unmetered 不参与 burn ranking；`--all` 标 `unrated`/`promo`/`train_on_data`/`unmetered`/`below_floor`。
9. **No fit / PAYG**：构造超大 workload；Go/Plus blocked；PAYG feasible → `recommended_subscription=null`、`cheapest_overall=opencode-console`；若 Console offering 缺失 → 无可行 setup，exit 2、两个推荐字段 null。
10. **Stale / variant / JSON**：`verified_at` 31 天前 → warning、exit 0；variant mismatch → unrated；JSON snapshot 固定 `fit` 枚举、nullable 推荐字段、全精度数字、无 `term` 列、稳定排序。

## 9. 工程结构与技术选型

- 语言：Go（单二进制；当前环境未安装 Go，实施前先装 latest stable；`go.mod`/CI 固定 go version，不写 “latest”）。
- 时区：Windows 默认没有 IANA 时区库，程序里 `import _ "time/tzdata"`；`init` 必须验证 IANA zone，`Local`/无效值回退 UTC 或提示。
- CLI：`spf13/cobra`。
- YAML：`gopkg.in/yaml.v3`。
- 表格：`olekukonko/tablewriter`（或等价；保持纯文本，不依赖 TTY）。
- 校验：JSON Schema（`santhosh-tekuri/jsonschema/v6` 或等价）+ 业务校验；YAML→JSON 转换后校验。
- 测试：标准 `testing` + `testdata/golden/`；固定 clock/timezone/float epsilon；`go test ./...`。
- CI：GitHub Actions 只跑离线 `fmt/vet/test/schema/golden`；live catalog drift 是 v0.2 的 scheduled/manual workflow，不阻塞普通 PR。
- 数据许可：v0.1 **不嵌入/分发** AA 或其他第三方质量分数（AA Terms of Use 禁止再分发，ADR-0018）；质量证据由用户本地 `quality.yaml` 提供；代码 Apache-2.0 与用户本地数据许可分开；frozen fixture 仅使用测试示例值。BenchLM 只在 v0.2 引入，CC BY-NC 4.0，需遵守其归属/非商业条款。
- 发布：GoReleaser（Win/Mac/Linux）；Apache-2.0；README 中英双语；30 秒 GIF。

建议目录：

```
cmd/quotasim/
internal/domain/      # plan/offering/workload/cost/fit/quality
internal/catalog/     # load + validate
internal/config/      # workload load/init
internal/cli/         # cobra commands + output
catalog/
  embed.go            # package catalog; //go:embed *.yaml
  *.yaml
schema/
  embed.go            # package schema; //go:embed *.json
  *.schema.json
testdata/golden/      # frozen math fixture + JSON snapshots
CONTEXT.md
docs/adr/
```

`cmd/catalog-sync` 不进入 v0.1 目录；它属于 v0.1.1/v0.2。

## 10. 里程碑（4 周，约 5h/周，vertical slice）

| 周 | 交付 |
|---|---|
| 1 | 仓库/模块/许可证/README 草稿；schema + frozen math fixture；monthly list cost / burn / assignment 引擎 + 第一批 golden；人工 review 的 31 模型快照草稿（一次 bootstrap，不随 CLI 发布） |
| 2 | time profile + price windows、peaks/fit 三态、bottleneck、window capacity；quality selected evidence/bands/rank + sensitivity；对应 golden |
| 3 | compare/rank 输出、双 verdict、`--json`/`--explain`、trap detection、错误/警告；`init` wizard/presets、文档 |
| 4 | CI（离线）+ GoReleaser + v0.1.0；自己每周用它算账；buffer |

v0.2（第 5–6 周，非 v0.1 承诺）：Ollama Pro/Max、billing terms/horizon、payg overflow + fallback、multi-source/vendor quality（BenchLM）、Go Teams、`simulate`/`whatif`/`import`、`catalog update`、`cmd/catalog-sync` + scheduled drift。第 5–6 周同时发中文社区/Reddit/HN、回 issue、写一篇算账方法论；v0.2 功能与社区并行。

## 11. 成功标准

- 4 周内发 v0.1.0；之后 v0.1.1 / v0.2.0。
- 自己每周用 `compare` 算账，不再手算烧池。
- 使用本地质量证据文件时能复现并解释 2026-12 的选型结论：日常 DeepSeek/GLM-5.3-Flash 随时区变化；疑难 Kimi（strong band）；GLM-5.3 是便宜量大但 hard 不入门；GLM-5.4 是陷阱 warning 但 unrated；MiniMax M3/Hy4 flash 这类“更便宜但 unrated”的模型为什么默认不推荐。
- verdict 同时给出 `cheapest point estimate`（可能是 Console PAYG）和 `cheapest fitting subscription`，不隐藏 PAYG 更便宜的事实。
- 没有 peaks 时明确写 `fit=unknown (monthly only)`，不声称无条件 fit；Step 5 不继承 Preview 分数。
- 1 个陌生人提 issue 或 PR。
- README 能让人 5 分钟内用本地 quality 文件（或 `--allow-unrated` 演示）跑出第一张表。

## 12. 风险与对策

| 风险 | 对策 |
|---|---|
| 质量分覆盖不全（本地文件可能只覆盖部分模型） | unrated 默认排除但可见；`--allow-unrated`；sensitivity 行；v0.2 多源/vendor |
| benchmark 与 OpenCode harness 不一致 | 记录 selected harness，输出标注；选择规则优先 OpenCode；v0.2 多 harness |
| 价格/额度变化快 | `verified_at` + 30 天警告；v0.1 人工 review 快照；`catalog-sync` + scheduled drift 推 v0.2；不运行时抓取 |
| 时区/工作时段假设错 | 输出 time profile、effective multiplier、share；`init` 校验 IANA zone；golden 用固定 offset + 单独 DST case |
| peak 平均价低估 5h 峰值 | 明确标注 count-only/average-priced estimate；不声称精确窗口账单；peak-specific pricing 留 v0.2 |
| 没有 peaks 被误读为完整 fit | `fit=unknown (monthly only)`；同时输出 window capacity；不写无条件 “Go fits” |
| 4 周范围再次膨胀 | §2 cut list 固定；catalog-sync/live drift 不进 v0.1；新需求进 v0.2 backlog |
| 免费/促销误导 | promo 是 offering flag + `--include-free`；unmetered 不参与 burn ranking；expiry unknown 警告 |
| 训练数据条款 | train_on_data 是 offering flag + `--allow-training`；默认排除 |
| 单一 benchmark 政策主观 | band 切分可在本地 quality 文件配置（缺失用默认值）；golden 锁定当前值；输出 selected evidence/harness |
| 变体错配（Step 5 Preview / base） | `variant` + `match: exact|unknown|mismatch`；unknown/mismatch 按 unrated；golden 断言 Step 5 不继承 Preview |
| AA / 第三方数据许可（AA 禁止再分发） | v0.1 不在仓库嵌入/分发第三方质量分数；用户本地提供 `quality.yaml`；README 说明用户自行核对来源条款；不运行时抓取 |
| 本地 quality 文件缺失 | 默认 warning + 全部 unrated；`--allow-unrated` 可用；README 说明如何提供本地文件 |
| BenchLM / 多源数据许可 | v0.1 不使用 BenchLM 数据；v0.2 只存带 attribution/source_url 的小快照（CC BY-NC 4.0），不 vendor 全量 dataset；商业化需 license 或改用原始 publisher |

## 13. v0.2 backlog

- Ollama Pro/Max：dollar pool、off-peak、无窗口；Ollama 模型 catalog。
- Billing terms：1/3/6/12 月 + horizon + 提前退出损失。
- Overage：payg + fallback（Go → Console）、blocked vs overflow、窗口溢出单次成本。
- Multi-source quality：`any_of` benchmark-band、vendor/user evidence、`--allow-vendor`；BenchLM 作为 provider——maintainer 从静态 `models.json` + manifest/SHA-256 同步，逐 benchmark 行记录 runBy/source/date/variant，lab-reported → vendor/estimated，benchmark-run/independent → supported；CC BY-NC 4.0 attribution。
- `cmd/catalog-sync`：显式 alias map、generated/manual 文件所有权、稳定排序、原子写入、`--check` diff、scheduled/manual live drift（不阻塞 PR CI）。
- Go Teams/seats。
- `simulate`（按天推进/实际 usage）、`whatif`、`import ccusage/OpenCode usage`。
- `catalog update`（GitHub Release 下载 + checksum）。
- Portfolio（多套餐组合）。
- cache_write / price_tiers / 币种换算。

## 附录 A：Go 31 个 chat 模型快照（2026-12-14）

价格 USD / 1M tokens；Go/Plus/Teams 是月额度 USD。`peak2x` 从 price windows 派生；`free` = promo；`train` = train_on_data；`contrib` = contributor。flags 都是 **offering 级**，不是 model 级；`-` 表示 `null`/unmetered，不是 0。Step 5（AA 35.8 是 Preview）、GLM-5.4、MiniMax M4、Hy4 flash 等没有本地 selected exact evidence 时默认 unrated；Teams 数据保留但 v0.1 不建模。Console PAYG 价格单独在 `offerings.console.yaml`，不能假设等于 Go 价格。

| model | in | cache | out | Go | Plus | Teams | flags |
|---|---:|---:|---:|---:|---:|---:|---|
| `glm-5.3` | 1.4 | 0.26 | 4.4 | 200 | 400 | 205 |  |
| `deepseek-v4.1-flash` | 0.15 | 0.003 | 0.6 | 100 | 200 | 105 | peak2x |
| `hy4-flash` | 0.07 | 0.003 | 0.281 | 100 | 200 | 105 |  |
| `glm-5.3-flash` | 0.15 | 0.03 | 0.5 | 60 | 180 | 65 |  |
| `hy4` | 0.834 | 0.042 | 2.501 | 60 | 240 | 65 |  |
| `kimi-k3.1-pro` | 2 | 0.2 | 10 | 60 | 120 | 65 |  |
| `longcat-2.5` | 0.3 | 0.006 | 1.2 | 60 | 240 | 65 |  |
| `mimo-v2.6-flash` | 0.14 | 0.0028 | 0.28 | 60 | 120 | 65 |  |
| `minimax-m3` | 0.3 | 0.06 | 1.2 | 60 | 180 | 65 |  |
| `muse-spark-1.2-contributor` | 0.1 | 0.002 | 0.2 | 60 | 120 | 65 | train,contrib |
| `muse-spark-1.3-contributor` | 0.1 | 0.002 | 0.2 | 60 | 120 | 65 | train,contrib |
| `qwen3.7-plus` | 0.4 | 0.04 | 1.6 | 60 | 180 | 65 |  |
| `step-5` | 1 | 0.1 | 2.7 | 60 | 180 | 65 |  |
| `qwen3.8-flash` | 0.15 | 0.016 | 0.47 | 30 | 90 | 35 |  |
| `minimax-m3.1-flash` | 0.15 | 0.015 | 0.6 | 20 | 80 | 25 |  |
| `claude-haiku-5-5` | 0.1 | 0.01 | 0.5 | 15 | 60 | 20 |  |
| `deepseek-v4-pro` | 0.66 | 0.022 | 1.98 | 15 | 60 | 20 | peak2x |
| `gemini-4-argon` | 4 | 0.2 | 20 | 15 | 60 | 20 |  |
| `glm-5.4` | 1.4 | 0.26 | 4.4 | 15 | 60 | 20 |  |
| `gpt-5.6-luna` | 0.2 | 0.02 | 1.2 | 15 | 60 | 20 |  |
| `gpt-6-luna` | 0.1 | 0.01 | 0.5 | 15 | 60 | 20 |  |
| `grok-4.7` | 2 | 0.5 | 6 | 15 | 60 | 20 |  |
| `kimi-k3` | 3 | 0.3 | 15 | 15 | 60 | 20 |  |
| `mimo-v2.6-pro` | 0.435 | 0.003625 | 0.87 | 15 | 60 | 20 |  |
| `minimax-m4` | 0.8 | 0.05 | 3.1 | 15 | 60 | 20 |  |
| `qwen3.8-max` | 2 | 0.25 | 6 | 15 | 60 | 20 |  |
| `qwen4-max` | 1.5 | 0.075 | 4.5 | 15 | 60 | 20 |  |
| `beam-contributor` | 0 | 0 | 0 | - | - | - | free,train,contrib |
| `iceman-contributor-free` | 0 | 0 | 0 | - | - | - | free,train,contrib |
| `muse-ember-1.1-free` | 0 | 0 | 0 | - | - | - | free |
| `subq-savant-1.4-free` | 0 | 0 | 0 | - | - | - | free |

排除：`jev-1.14`、`gemini-decision-1`、`gpt-6-luna-decision`（decision）；`text-embedding-3-small`、`qwen3-embedding-8b`、`gemini-embedding-2`（embedding）。
