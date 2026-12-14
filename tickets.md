# Tickets: quotasim v0.1

Build the v0.1 local-first CLI described in `SPEC.md` (OpenCode Go / Go Plus / Console PAYG, 31 Go chat models, single AA coding benchmark) using tracer-bullet vertical slices.

Work the **frontier**: any ticket whose blockers are all done. For a purely linear chain that means top to bottom.

## 仓库脚手架、CLI 入口与许可证

**What to build:** 一个可构建、可运行的 `quotasim` 仓库骨架，固定 Go 版本（1.27.5），使用 `spf13/cobra` 搭建根命令与 `--help`，讲清 v0.1 的范围与非目标，并带 Apache-2.0 LICENSE 与中英双语 README 草稿骨架。

**Blocked by:** None — can start immediately

- [x] Go module 固定 Go 1.27.5，`go build ./cmd/quotasim` 成功
- [x] CLI 入口使用 `spf13/cobra` 搭根命令；`go run ./cmd/quotasim --help` 可执行并显示 slogan、v0.1 覆盖项，以及明确不答项（Ollama、年付、payg overflow、Go Teams、多源质量、catalog-sync）
- [x] `go test ./...` 通过（至少一个 CLI 冒烟测试）
- [x] 仓库根有 Apache-2.0 LICENSE 与 README 中英双语草稿骨架

**Status:** done — 验证：`gofmt -l .` 无输出、`go vet ./...` 通过、`go test ./...` 通过、`go build ./cmd/quotasim` 成功、`go run ./cmd/quotasim --help` 输出完整；独立代码审查 `reviewer-hy4-flash`：阻断/应修均为无（3 条非阻断建议留待后续票参考）。

【图谱引导】本任务含代码结构判断（跨文件/调用关系/影响面）。先用 execute 调 codebase-memory-mcp：`await tools["codebase-memory-mcp"].search_graph({...})`；工具不在可见目录时先 `tools.search({query:"codebase-memory"})` 发现。
证据档默认 Verify（Scout 仅快速正查；负向/全量/死代码结论必须 check_index_coverage）。
汇报闸门：结构性结论要么走过图谱调用，要么写明 grep/read 已足够的**具体理由**；无理由裸声明视为未过闸。

## JSON Schema 嵌入层 + frozen math fixture

**What to build:** 可离线加载并校验 catalog 与 workload 的 JSON Schema 层，以及一份与生产 catalog 解耦的冻结数学夹具，作为后续引擎金标准测试的共同输入。

**Blocked by:** 仓库脚手架、CLI 入口与许可证

**技术选型与分包约束（SPEC §5.1/§9）：**
- JSON Schema 校验使用 `santhosh-tekuri/jsonschema/v6`（或等价）；YAML 解析使用 `gopkg.in/yaml.v3`；YAML→JSON 转换后执行 schema 校验。
- `schema/embed.go` 属于 `package schema`，用 `//go:embed *.json` 嵌入同目录 schema 文件（`go:embed` 不允许 `../`）。
- `catalog/embed.go` 属于 `package catalog`，用 `//go:embed *.yaml` 嵌入同目录 catalog YAML；生产 catalog 快照由 T04 落地，本票不提前写生产数据，但加载/校验接口按此分包边界设计；`internal/catalog` 只负责加载/校验。
- frozen fixture 与生产 catalog 快照解耦（不混入 catalog/ 生产数据），使用固定时钟 `2026-12-14T00:00:00Z` 与固定偏移时区 `Etc/GMT+7`。

**验收项：**
- [x] workload / plans / models / offerings / quality 的 JSON Schema 已嵌入并通过 schema 测试
- [x] YAML→JSON 转换后执行 schema 校验的加载路径可用，非法输入被拒绝
- [x] frozen math fixture 使用固定时钟 `2026-12-14T00:00:00Z` 与固定偏移时区 `Etc/GMT+7`，覆盖 daily/hard 任务、peaks、三 plan 及所需 offerings/quality evidence
- [x] 业务校验基础设施覆盖 SPEC §7 全部 bounds：token/count 非负、prices ≥ 0、cache_hit_rate ∈ [0,1]、per_month ≥ 0、peak counts 非负且 ≤ per_month、metered allowance > 0、multiplier > 0、active duration > 0、quality score ∈ [0,100]、bands ordered/gapless、price windows 不重叠、active intervals 非空
- [x] 合法夹具通过校验；上述每一条边界违规类都有对应负向夹具/测试并断言被拒绝

**Status:** done — 验证：`gofmt -l .` 无输出、`go vet ./...` 通过、`go test -count=1 ./...` 通过；独立代码审查 `reviewer-hy4-flash` 发现 1 条应修（非周日跨午夜 price window 区间展开误判重叠）→ 同 worker 修复并补正向回归 → 复审通过；非阻断建议（`FS()` 引用、`LoadX` 重复）记录留待后续。

### Verification

```bash
gofmt -l .        # 必须无输出
go vet ./...
go test ./...
```

Go 1.27.5 在 `~/.local/bin/go`。

## 月度成本、烧池与自动分配引擎 + 第一批 golden

**What to build:** 从 workload + fixture 算出三 plan 的月度 list cost、burn、effective cost、PAYG actual、逐任务最优分配与规则 A 双判定的引擎，并由第一批 golden 测试锁定 SPEC §8.1 的数值。

**Blocked by:** JSON Schema 嵌入层 + frozen math fixture

**技术选型与边界（SPEC §4.2–4.5、§9）：**
- 引擎放在 `internal/domain/`（plan/offering/workload/cost/fit/quality 计算），纯 Go 标准库、不新增依赖；不得放进 `internal/catalog/`（该包只做加载/校验）；本票不碰 `cmd/`、`internal/cli/`（CLI 归 T10/T11）。
- T03 只消费 fixture 中每条模型已 `selected: true` 的 evidence，仅做基础资格判断：`band ≥ quality_floor` 且 `match=exact`，并排除 promo/train_on_data/unmetered；「多候选选优（exact/OpenCode harness）、harness 标注、unrated warning、sensitivity、rank 排序」全部归 T08，T03 不实现。
- verdict 只按 `monthly_fit = (monthly_burn_pct ≤ 100%)` 判定，**忽略 fixture 中的 peaks**（三态 fit / window_fit / bottleneck 归 T07）；PAYG 无 meter 按 `fit=yes`（SPEC §6.3）。
- tie-break 方向（SPEC §4.5）：更高 quality band → 更低 list cost → 更短模型名 → offering id 升序。

**验收项：**
- [x] list cost 正确应用 `/1,000,000`；burn_fraction 与 burn_pct 区分清楚
- [x] PAYG actual = Σ per_month × list_cost；subscription actual = plan price
- [x] 按 task 从 eligible set 选 burn_fraction 最低 offering；同值按 tie-break：更高 quality band → 更低 list cost → 更短模型名 → offering id 升序
- [x] 基础质量资格可用：仅消费每条模型 `selected: true` 的 evidence，`band ≥ quality_floor` 且 `match=exact`；promo/train_on_data/unmetered 默认不参与自动分配
- [x] verdict 的 fit 仅按 `monthly_fit = (monthly_burn_pct ≤ 100%)` 判定（不检查 peaks）；PAYG 视为 `fit=yes`
- [x] golden：daily DeepSeek list `0.005484`、hard Kimi `0.332`；Go 月 burn `15.4785%`、Go Plus `7.7393%`、PAYG `$9.9452`
- [x] golden：`recommended_subscription=opencode-go`、`cheapest_overall=opencode-console`；daily=DeepSeek V4.1 Flash、hard=Kimi K3.1 Pro

**Status:** done — 验证：`gofmt -l .` 无输出、`go vet ./...` 通过、`go test -count=1 ./...` 通过；独立代码审查 `reviewer-hy4-flash`：阻断/应修均为无（4 条非阻断建议留待后续：`Verdict.Warnings` 未用、infeasible actual cost 语义、allowance 除零 guard、tie-break 注释）。

### Verification

```bash
gofmt -l .        # 必须无输出
go vet ./...
go test -count=1 ./...
```

Go 1.27.5 在 `~/.local/bin/go`。

## Catalog 快照：31 模型与 Go/Go Plus/Console PAYG offerings

**What to build:** 一份人工审阅、提交进仓库的 v0.1 catalog 快照：31 个 Go chat 模型、27 付费 + 4 免费、三 plan offerings 与完整的 offering 级属性、来源 URL 与核验日期，并支持从目录覆盖加载。

**Blocked by:** JSON Schema 嵌入层 + frozen math fixture

**技术选型、分包边界与数据来源：**
- `catalog/embed.go` 属 `package catalog`，用 `//go:embed *.yaml` 嵌入同目录 YAML（`go:embed` 不允许 `../`）；本票落地的数据文件为 `catalog/plans.yaml`、`catalog/models.yaml`、`catalog/offerings.go.yaml`、`catalog/offerings.console.yaml`。
- `internal/catalog` 只做加载/校验（沿用 T02 边界），不写业务计算；本票不改 `internal/domain`、`cmd/`、`internal/cli/`；`--catalog DIR` 的 CLI 接线归 T13。
- 嵌入快照与显式目录覆盖：`catalog` 包暴露嵌入 FS；`internal/catalog` 提供按目录读取并复用现有 `LoadPlans`/`LoadModels`/`LoadOfferings` 的入口（两条来源都必须执行 schema + 业务校验）。
- 范围排除：本票**不**产出 `quality.yaml`、`NOTICE`/`ATTRIBUTION`、selected evidence、bands、step-5 variant 核对、unrated 判定（全部归 T05）；T04 只在 offering 上填准 `provider`/`provider_model_id`/`variant` 供 T05 映射。
- 数据来源：Go/Plus token prices、allowance、flags、peak2x 以 SPEC.md 附录 A（2026-12-14 快照）为准；模型元数据（vendor/context/open_weights/family/release_date）以 OpenCode Go models 接口/文档 2026-12-14 快照为准（`https://opencode.ai/inference/go/v1/models` 或对应文档）；Console PAYG 价格以 `https://opencode.ai/docs/console/models/` 或对应 Console 模型列表快照为准（每条自带独立 `source_url` + `verified_at`，不得照抄 Go 价或 frozen fixture 演示价）；无法从来源核验的数据不编造，停下报编排者。
- 运行时不得联网；本票不实现 `catalog-sync` / live drift。

**验收项：**
- [x] 31 个模型全部入库（decision/embedding 6 个模型不进入），字段含 vendor/context/open_weights/family/release_date
- [x] Go、Go Plus、Console PAYG 三套 offerings 完整；promo / train_on_data / contributor / effective_until / price schedule / peak2x windows 都是 offering 级
- [x] allowance 语义正确：metered subscription 为正数，PAYG 与 unmetered/free 为 `null`（附录 `-` 不写成 0）
- [x] 所有标 `peak2x` 的模型（至少 `deepseek-v4.1-flash` 与 `deepseek-v4-pro`）的 Go offering price windows 按 UTC 工作日 01:00–04:00、06:00–10:00 写 2×；Console PAYG 价格来自独立来源，不假设等于 Go 价格
- [x] 每条价格有 `source_url` + `verified_at`（同一快照日期）；free/promo offering `effective_until: null` 且 notes 写 "limited-time free; expiry not published"
- [x] 加载器支持嵌入快照与显式目录覆盖两种来源，且两条路径都经过 schema + 业务校验
- [x] schema/一致性测试通过：覆盖 31 模型、三 plan、flags、allowance 规则、`catalog/embed.go` 嵌入文件集合

**Status:** done — 验证：`gofmt -l .` 无输出、`go vet ./...` 通过、`go test -count=1 ./...` 通过；独立代码审查 `reviewer-hy4-flash` 发现 1 条应修（embed 测试精确 4 文件集合会在 T05 加 quality.yaml 后失败）→ 同 worker 改为超集断言 → 复审通过。数据说明：Console 精确同 ID 仅 16/31，其余未做模糊别名；Go deepseek-v4.1-flash variant 为 `...-1214`（Console `...-1017`），T05 映射需按 exact/mismatch 规则处理，不得回改 T04 数据。

### Verification

```bash
gofmt -l .        # 必须无输出
go vet ./...
go test -count=1 ./...
```

Go 1.27.5 在 `~/.local/bin/go`。

## AA 质量证据与归属

**What to build:** 人工核验的 AA Coding Agent Index v2.1 质量证据快照与合规归属文件，明确区分 exact evidence 与 unrated，且不把 Preview 分数错配给 Go 的 `step-5`。

**Blocked by:** Catalog 快照：31 模型与 Go/Go Plus/Console PAYG offerings

**Blocker — owner decision required (2026-12-14):** 实现者在核验 Artificial Analysis Terms of Use（last revised September 15 2026）后按票面红线停止：§2.1 仅授予 personal, noncommercial use 的有限许可；§2.2(a)/(d) 禁止 distribute/host/copy/reproduce/republish/transmit Site 内容。嵌入 AA 分数并以 Apache-2.0 公开发布不在许可范围内。T05 尚未落任何数据/文件；需 owner 决定：取得 AA 书面许可、批准更换质量数据源（需修订 SPEC 锁定项）、或调整分发/数据获取方式。编排者已独立复核条款页面。等待 owner 决定，暂不派单。

**技术、加载与范围边界：**
- `catalog/quality.yaml` 放在 `catalog/`，由 `catalog/embed.go` 的 `//go:embed *.yaml` 自动纳入（**不要改 `catalog/embed.go`**；`catalog/embed_test.go` 已改为超集断言，需保持通过）。
- `internal/catalog/snapshot.go` 增加 `QualityFile = "quality.yaml"` 与 `Snapshot.Quality`；`loadSnapshotFS` 读取并 `LoadQuality` 校验；`LoadEmbeddedSnapshot`/`LoadSnapshotDir`/`LoadSnapshotFS` 两条来源都把 quality 纳入 schema + 业务校验。bands/selected 校验复用现有 `TestQualityBusinessValidation` 的规则，不重复实现。
- 范围边界：T05 只落 quality 数据、归属文件与校验；**不实现** rank / sensitivity / 多候选选择（exact 与 OpenCode harness 优先级）/ harness 输出标注 / unrated warning（全部归 T08）；不改 `internal/domain` 计算；不实现 T06/T07/T09+；运行时不得联网（构建/数据采集阶段可联网核验来源）；不实现 `catalog-sync`/live drift；不引入 BenchLM/多源质量（v0.2）；**绝不静默取最大值**。
- **不得回改 T04 已提交的 catalog variant 数据**。
- 数据来源（AA Coding Agent Index v2.1，measured_at `2026-12-12`，`source_url: https://artificialanalysis.ai/agents/coding-agents`，`source: independent`）与 golden 锚点：
  - `kimi-k3.1-pro`：variant `Kimi K3.1 Pro`、benchmark_model_id `kimi-3-1-pro`、harness `kimi-code-cli`、score `48.6`
  - `glm-5.3`：variant `GLM-5.3`、benchmark_model_id `glm-5-3`、harness `opencode`、score `40.1`
  - `deepseek-v4.1-flash`：variant `DeepSeek V4.1 Flash 1017`、benchmark_model_id `deepseek-v4-1-flash`、harness `deepseek-harness`、score `36.8`
  - Step 5：AA 侧 variant `Step 5 Preview`、score `35.8`（Go offering variant 为 `step-5`，不得匹配继承）
  - 其余在 AA Coding Agent Index v2.1 有分的模型：从上述 AA 来源逐条人工核验录入；无法核验的模型保持 unrated，不编造；若来源不可用或数据条款不允许嵌入，停止并报编排者。
- DeepSeek variant 张力：AA 1017 证据对 Console offering `deepseek-v4.1-flash-1017` 为 `exact`；对 Go/Go Plus `deepseek-v4.1-flash-1214` 必须为 `mismatch` → unrated，不得继承 36.8；不得回改 T04 variant。
- `step-5`：Go offering `step-5` 与 AA `Step 5 Preview` 不匹配 → `match: mismatch` 并按 unrated 处理，不继承 35.8；记录核对结论。
- 无 exact evidence 的模型（GLM-5.4、MiniMax M4、Hy4 flash 等）保持 unrated。

**验收项：**
- [ ] 核对 Artificial Analysis 数据条款；仓库加入 `NOTICE`/`ATTRIBUTION`（source URL、snapshot date 2026-12-12、不暗示 endorsement，代码 Apache-2.0 与数据许可分开）；若条款不允许嵌入则停止并报编排者
- [ ] `catalog/quality.yaml` 含 AA Coding Agent Index v2.1（快照 2026-12-12）selected evidence：有分模型各恰好一条 `selected: true`，含 variant/benchmark_model_id/harness/score/source/source_url/measured_at/match；至少包含上述 4 个 golden 锚点且数值准确
- [ ] 明确记录 Go `step-5` 与 AA `Step 5 Preview` 的 variant 核对结论；不匹配则 `match: mismatch` 并按 unrated 处理，不继承 35.8
- [ ] 记录 DeepSeek 映射结论：Console `...-1017` exact、Go/Go Plus `...-1214` mismatch→unrated，不继承 36.8，未回改 T04 variant
- [ ] 无 exact evidence 的模型（如 GLM-5.4、MiniMax M4、Hy4 flash）保持 unrated；不静默取最大值
- [ ] bands 默认值（frontier≥55、strong≥45、standard≥30、basic≥0）与 ordered/gapless 校验测试通过
- [ ] `internal/catalog` snapshot 嵌入与显式目录两条加载路径都包含并校验 `Quality`，`Snapshot.Quality` 可用；一致性测试验证 quality evidence 与模型/offering variant 映射规则

### Verification

```bash
gofmt -l .        # 必须无输出
go vet ./...
go test -count=1 ./...
```

Go 1.27.5 在 `~/.local/bin/go`。

## 时间画像与价格窗口加权

**What to build:** 把用户时区与 active hours 投影到 UTC，按周计算价格窗口重叠比例与 effective multiplier，并把它应用到 task list cost，覆盖固定偏移与 DST。

**Blocked by:** 月度成本、烧池与自动分配引擎 + 第一批 golden

- [ ] active intervals 按 reference week 投影到 UTC；`share_base + Σ share_w = 1`，price windows 不允许重叠或留空洞
- [ ] `effective_multiplier = share_base × 1 + Σ share_w × multiplier_w` 并按 SPEC §4.1 公式作用于 offering 全部 token 价格
- [ ] IANA 时区处理正确，程序内含 `time/tzdata`；`Etc/GMT+7`、`Etc/GMT-8`、`America/Vancouver` 可用
- [ ] golden #6：固定 UTC−7 工作日 09–18 → DeepSeek list `$0.005484` 且 daily 选 DeepSeek；固定 UTC+8 → share `7/9`、multiplier `16/9`、DeepSeek `$0.009749333` 且 GLM-5.3-Flash 略胜
- [ ] 单独的 `America/Vancouver` 冬/夏 DST 测试通过，不与 UTC−7 golden 数字混用

## 峰值场景、三态 fit、瓶颈与窗口容量

**What to build:** 可选的 peak scenario 校验，以及三态 fit（`yes|no|unknown`）、瓶颈判定、窗口容量与平均价估计标注。

**Blocked by:** 时间画像与价格窗口加权

- [ ] peak counts 校验：非负且每类 ≤ `per_month`；不可能场景（如 5h hard 40、monthly hard 25）报校验错误
- [ ] `monthly_fit`、`window_fit`、`fit`、`fit_scope` 语义符合 SPEC §4.2；无 peaks 时 `fit=unknown`（monthly only），窗口未检查不写无条件 fit
- [ ] bottleneck 取已检查 limit 中 `burn_pct / limit_pct` 最大者，且 ratio 保留全精度
- [ ] window capacity 对 metered offering 计算 `floor(limit_pct/100 × allowance / list_cost)`；unmetered 无容量；零 list cost + 正 allowance 为 `∞`
- [ ] peak 输出明确标注 count-only, average-priced estimate
- [ ] golden #7：hard per_month=100、five_hours=40、week=40 时 Kimi monthly `55.333%`、5h `22.133%`、week `22.133%` → `fit=no`、bottleneck 5h ratio `1.10665`；无 peaks 时 window capacity 5h=36、week=90、month=180

## 质量证据选择、分档与质量敏感性

**What to build:** 完整的质量证据选择与分档规则、harness 标注、rank 数据排序及“最便宜 excluded 候选”的敏感性输出，禁止静默取最大值。

**Blocked by:** 月度成本、烧池与自动分配引擎 + 第一批 golden

- [ ] 每个模型/offering 恰好一条 `selected: true`；selection：exact variant 优先，其次 OpenCode harness，否则经 review 的独立记录
- [ ] `match` 为 `unknown`/`mismatch` 或 variant 与 offering 不一致时按 unrated 处理并产生 warning
- [ ] bands 按分数有序、无缺口、覆盖 0–100；task quality floor 驱动 eligible set
- [ ] harness 不等于 OpenCode 时输出标注 "score measured in X; may differ from OpenCode"
- [ ] rank 排序按 effective cost 升序，同值按 burn、list cost、模型名、plan id、offering id
- [ ] 每个 task × plan 输出最便宜 excluded 候选、原因（below_floor / unrated / promo / training / unmetered）与成本差；文案只写 "selected model costs X× as much" 或 "burn is X× higher"，不写 "X× cheaper"
- [ ] golden #5：GLM-5.3=40.1 OpenCode standard、Kimi=48.6 strong；Kimi selected costs `5.9×` as much as GLM-5.3、`7.3×` as much as MiniMax M3；合成 OpenCode 40.1 vs 其他 harness 46 仍选 40.1（standard）而非静默取 max

## `init` 命令：presets / wizard / 原子写入

**What to build:** 端到端可用的 `quotasim init`：命名预设、简短 wizard、IANA 时区校验、拒绝意外覆盖与原子写入。

**Blocked by:** JSON Schema 嵌入层 + frozen math fixture

- [ ] 支持 `init [--preset light|typical|heavy] [--yes] [--force] [--dir DIR]`
- [ ] presets：light = 100 daily + 8 hard；typical = 300 + 25；heavy = 800 + 60；token profile 与 SPEC §5.6 一致
- [ ] wizard 的“每工作日任务数”按 22 工作日/月换算月度计数；`--preset` 直接用月度计数
- [ ] 系统时区为有效 IANA zone 时使用，否则提示或回退 UTC；active_hours 默认工作日 09–18
- [ ] 默认写 XDG 配置路径（Windows 用 os.UserConfigDir）；已有 workload 不覆盖除非 `--force`；写入为原子替换
- [ ] 打印下一步提示 `quotasim compare`；输出 workload 通过 schema 校验

## `compare` 命令：表格、双判定、警告、`--plan`、`--explain`

**What to build:** 端到端 `quotasim compare`：读取 workload，比较三 plan，输出紧凑表格、规则 A 双 verdict、警告、排序与解释模式。

**Blocked by:** Catalog 快照：31 模型与 Go/Go Plus/Console PAYG offerings；AA 质量证据与归属；时间画像与价格窗口加权；峰值场景、三态 fit、瓶颈与窗口容量；质量证据选择、分档与质量敏感性

- [ ] 默认比较 Go / Go Plus / Console PAYG；`--plan go|go-plus|payg` 只保留一个
- [ ] 输出顺序：结论在表格上方，同时打印 `Cheapest point estimate` 与 `Cheapest fitting subscription`；不隐藏 PAYG 更便宜
- [ ] 表格列：PLAN、ACTUAL $/MO、FIT、BOTTLENECK、ASSIGNMENT；FIT 呈现 `yes|no (blocked)|unknown (monthly only)`；无 peaks 不写 `yes`
- [ ] 推荐规则 A：`fit=yes` 中最便宜订阅；否则 `fit=unknown` 中最便宜并 warning；否则 null；`cheapest_overall` 含可行 PAYG；无任何可行 setup 时 exit 2 仍输出表格
- [ ] 排序先 `fit=yes`、再 `fit=unknown`、最后 `no`；同组按 actual cost、total burn、plan id；PAYG 不参与 total burn tie-break
- [ ] 警告覆盖：数据过期（>30 天）、无 peaks 导致 fit=unknown、unrated/promo/training/unmetered 被排除、harness 非 OpenCode、v0.1 不答项
- [ ] `--explain` 展开每个 task 的 list/burn/effective、price window share、selected quality evidence
- [ ] `--include-free` / `--allow-training` / `--allow-unrated` 只控制可见性，不自动让 unmetered 参与 burn 排名
- [ ] golden：对照 SPEC §6.1 sample（verdict 文案、Go/Go Plus/PAYG 行与 assignment）

## `rank` 命令：合格排序、`--all`、过滤器、next excluded

**What to build:** 端到端 `quotasim rank --task <name>`：按任务质量门槛排 eligible 模型，`--all` 展示全部与状态，并列出最便宜 excluded 候选。

**Blocked by:** Catalog 快照：31 模型与 Go/Go Plus/Console PAYG offerings；AA 质量证据与归属；质量证据选择、分档与质量敏感性

- [ ] 支持 `rank --task hard [--plan ...] [--all] [--include-free] [--allow-training] [--allow-unrated]`
- [ ] 默认只显示 eligible；按 effective cost 升序及规定的 tie-break
- [ ] 输出列：MODEL、PLAN、LIST $/TASK、BURN/TASK、EFFECTIVE $/TASK、QUALITY (harness)；表头显示 task 与质量门槛/benchmark 版本
- [ ] `--all` 增加 STATUS 列：unrated / promo / train_on_data / unmetered / below_floor
- [ ] 表后列出每个 task × plan 的可比 excluded 候选与原因，敏感性文案符合规范
- [ ] 未知 task 名称报错并列出可用值
- [ ] goldens #5/#8：GLM-5.3 below floor、MiniMax M3 unrated 的敏感性行与成本倍数正确

## 陷阱检测 warnings

**What to build:** 扫描 catalog 全部 offering 的陷阱检测规则，并把这些 warning 接入 `compare`/`rank` 输出，同时不把被过滤/unrated 的 offering 放进自动分配。

**Blocked by:** `compare` 命令：表格、双判定、警告、`--plan`、`--explain`；`rank` 命令：合格排序、`--all`、过滤器、next excluded

- [ ] same price, lower allowance：完整 price schedule（含 windows）相同且 allowance 比值 ≤0.5；golden #2 GLM-5.4 vs GLM-5.3 → hard burn `1.250667%` vs `0.0938%`，比值 `13.333×`
- [ ] sticker vs burn：同 plan、同 task profile 下 list cost 更低但 burn_fraction 更高；golden #3 Step 5 vs GLM-5.3：hard list `$0.12` vs `$0.1876`，burn `0.2000%` vs `0.0938%`，unit cost 比 `2.1322×`，文案用 burn/effective unit cost，不写 actual bill cheaper
- [ ] dominated offering：同 plan 内另一 offering 在所有 task profile 的 time-weighted list cost ≤ 它、allowance ≥ 它、band ≥ 它（或都 unrated），标“被支配”但不删除
- [ ] Go Plus unit value：`unit_allowance = allowance / plan_price`；仅在 Plus < Go 时警告（0.5×/0.75× 告警，1.0× 不告警）；golden #4
- [ ] promo / training / unmetered 标 flag、默认排除并输出原因
- [ ] 检测范围包含 unrated/被过滤的 offering，自动分配不受影响
- [ ] warnings 出现在 compare/rank 的人类输出与后续 JSON 中

## JSON 输出、校验错误与退出码加固

**What to build:** 为 `compare`/`rank` 提供稳定冻结的 `--json` 输出，并补齐数据校验、错误信息、警告与退出码边界。

**Blocked by:** `compare` 命令：表格、双判定、警告、`--plan`、`--explain`；`rank` 命令：合格排序、`--all`、过滤器、next excluded；陷阱检测 warnings

- [ ] `--json` 输出 `schema_version: 1` 及 SPEC §6.3 字段：workload、verdict（可为 null 的推荐字段与成本）、setups（fit、fit_scope、monthly_fit、window_fit、bottleneck、assignment）、warnings
- [ ] `--json` 不打印表格或颜色；数值保留全精度不提前舍入；枚举与排序稳定
- [ ] `verified_at` 超过 30 天警告但 exit 0；`effective_until` 已过期排除并警告；`promo` 且 expiry null 警告 "expiry not published"
- [ ] benchmark version 不匹配报错；未知 plan/model/task 报错并列出可用值；`cache_read: null` 按 input price 计并警告
- [ ] 无可行 setup（包括 PAYG 缺 eligible Console offering）时两个推荐字段为 null、exit 2 且仍打印表格/JSON
- [ ] `--catalog DIR` 覆盖在 compare/rank 上端到端可用
- [ ] goldens #9/#10：无 fit/PAYG 场景、stale/variant/JSON snapshot、exit code 边界

## 离线 CI、GoReleaser 与 v0.1.0 发布就绪

**What to build:** 离线 CI、跨平台发布配置与定稿文档，使仓库达到可发布 v0.1.0 的状态（tag/push 留给 owner 批准）。

**Blocked by:** JSON 输出、校验错误与退出码加固

- [ ] GitHub Actions 只跑离线 `fmt/vet/test/schema/golden`，不含 live drift 检查
- [ ] GoReleaser 配置 Win/Mac/Linux 构建与归档；`goreleaser release --snapshot --clean` 本地验证成功
- [ ] README 定稿（中英双语）：5 分钟跑出第一张表、覆盖与非目标、时间/峰值假设、数据来源与归属
- [ ] `--help` 与 README 一致列出 v0.1 不答项
- [ ] NOTICE/ATTRIBUTION 定稿；无构建产物/二进制进入 git
- [ ] 发布检查单完成；不擅自 tag/push，明确列出需 owner 批准的动作
