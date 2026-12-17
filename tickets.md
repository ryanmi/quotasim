# Tickets: quotasim v0.1

Build the v0.1 local-first CLI described in `SPEC.md` (OpenCode Go / Go Plus / Console PAYG, 31 Go chat models, single quality benchmark contract with local user-supplied quality evidence) using tracer-bullet vertical slices.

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
- 范围排除：本票**不**产出 `quality.yaml`、`NOTICE`/`ATTRIBUTION`、selected evidence、bands、step-5 variant 核对、unrated 判定（质量证据由 T05 本地质量契约处理，不嵌入）；T04 只在 offering 上填准 `provider`/`provider_model_id`/`variant` 供质量映射。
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

**Status:** done — 验证：`gofmt -l .` 无输出、`go vet ./...` 通过、`go test -count=1 ./...` 通过；独立代码审查 `reviewer-hy4-flash` 发现 1 条应修（embed 测试精确 4 文件集合会阻碍未来 catalog YAML 扩展）→ 同 worker 改为超集断言 → 复审通过。数据说明：Console 精确同 ID 仅 16/31，其余未做模糊别名；Go deepseek-v4.1-flash variant 为 `...-1214`（Console `...-1017`），T05 映射需按 exact/mismatch 规则处理，不得回改 T04 数据。

### Verification

```bash
gofmt -l .        # 必须无输出
go vet ./...
go test -count=1 ./...
```

Go 1.27.5 在 `~/.local/bin/go`。

## 本地质量证据契约与加载

**What to build:** v0.1 的本地质量证据契约与加载路径：仓库不分发第三方质量数据，用户通过默认 `~/.config/quotasim/quality.yaml` 或 `--quality FILE` 提供符合 `schema/quality.schema.json` 的本地文件；实现并测试路径解析、加载、校验与缺失语义。

**Blocked by:** Catalog 快照：31 模型与 Go/Go Plus/Console PAYG offerings

**Owner decision (2026-12-14):** AA Terms of Use（revised 2026-09-15）§2.1 仅允许 personal, noncommercial use，§2.2(a)/(d) 禁止再分发；owner 批准改为**用户本地提供质量文件**（ADR-0018）。本票不嵌入任何 AA 或其他第三方质量分数。

**技术选型与范围边界：**
- 不改 `catalog/embed.go`、不新增 `catalog/quality.yaml`、不修改 T04 已提交的 catalog 数据；`catalog/` 保持 4 个 YAML（plans/models/offerings.go/offerings.console）；`Snapshot` 不新增嵌入 Quality。
- 在 `internal/catalog` 提供本地质量文件加载入口（如 `LoadQualityFile(path)` 或等价），复用既有 `LoadQuality`（YAML→JSON→schema + 业务校验）；在 `internal/config` 提供默认路径解析 `~/.config/quotasim/quality.yaml`（XDG；Windows `os.UserConfigDir()`）与默认空 quality 语义（空 evidence + 默认 bands `frontier55/strong45/standard30/basic0`）。不实现 CLI 命令/flag 接线（`--quality` 归 T10/T11/T13），不改 `internal/domain` 计算。
- 行为契约：默认路径缺失 → CLI 产生 warning + 空 evidence + 默认 bands，所有模型 unrated（`--allow-unrated` 可强制加入）；显式路径缺失/不可读/schema/business 校验失败 → 错误（exit 1，由 T10/T11/T13 接线）。
- 范围边界：不实现 rank / sensitivity / 多候选选择 / harness 输出标注 / unrated warning 文本（归 T08/T10/T11）；运行时不得联网；不实现 `catalog-sync`/live drift；不引入 BenchLM/多源质量；绝不静默取最大值；不改 T04 variant 数据。
- 测试使用临时文件或 frozen fixture 构造合成数据；不写生产 quality 数据。

**验收项：**
- [x] `catalog/` 仍只有 plans/models/offerings.go/offerings.console 四个 YAML（无 quality.yaml、无第三方分数）；`catalog/embed_test.go` 通过
- [x] 默认路径解析按 XDG/`os.UserConfigDir()` 得到 `.../quotasim/quality.yaml`（可用注入 HOME/配置目录测试）
- [x] 本地质量文件加载入口复用 schema + 业务校验：合法合成 quality 通过；非法 schema/业务（bands、selected、score、benchmark version 等）被拒绝；显式缺失返回可区分错误
- [x] 默认文件缺失的库级 helper/语义可构造空 evidence + 默认 bands（供 CLI warning/unrated 路径使用），不静默编造分数
- [x] 不修改 T04 catalog 数据；不嵌入/编写 AA 分数；无运行时联网；不改 `internal/domain`/`cmd`/`internal/cli`
- [x] 测试覆盖上述行为；`gofmt -l .`、`go vet ./...`、`go test -count=1 ./...` 通过

**Status:** done — 验证：`gofmt -l .` 无输出、`go vet ./...` 通过、`go test -count=1 ./...` 通过；独立代码审查 `reviewer-hy4-flash`：阻断/应修均为无（3 条非阻断建议记录：benchmark 常量重复、DefaultQuality 不复用于加载器、负向测试可按层断言）。实现：`LoadQualityFile`、`internal/config` 默认路径/空 quality helper、测试。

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

**技术选型、范围与投影规则：**
- 时间投影与 list cost 加权仍在 `internal/domain/`（`ListCost`/`Compute`）实现，纯 Go 标准库；`time/tzdata` blank import 放在 `internal/domain`（不改 `cmd/`）；不改 `internal/catalog` 校验逻辑（窗口重叠/跨午夜校验沿用 T02 的 `validatePriceSchedule`，不在引擎重复实现）、不改 `catalog/` 生产 YAML 数据（T04）、不碰 `cmd/`/`internal/cli/`。
- 范围边界：不实现 T07（peaks/三态 fit/bottleneck/window capacity）、T08（质量选择/分档/sensitivity）、CLI 接线、运行时联网、catalog-sync；不引入新依赖。
- Reference week：固定锚点为 `2026-12-14`（周一，SPEC §8 固定时钟所在周）的本地日历周（Mon 00:00–next Mon 00:00）；将其 `time_profile.active_hours` 按 IANA zone 投影到 UTC；`start` inclusive、`end` exclusive；跨午夜 interval 切分后映射到 UTC 周（Mon 00:00 UTC 起 7 天），跨周溢出的部分回绕到周起点（mod 7 days），与 offering 的 UTC 周窗口对齐。
- 对每个 offering，按投影后 active 区间与 `price_schedule.windows` 的重叠时长比例得到各 `share_w`；由构造取 `share_base = 1 - Σ share_w`，保证 `share_base + Σ share_w = 1`（窗口合法性由 T02 校验保证，不在引擎重复检测空洞/重叠）；`effective_multiplier = share_base × 1 + Σ share_w × multiplier_w`；将 multiplier 作用于 SPEC §4.1 全部 token 价格（input/cache_read/output），对每个 offering × task 计算加权 list cost；无窗口/无重叠时 multiplier = 1。
- DST 测试日期（Go 1.27.5 `time/tzdata` 实测 `America/Vancouver` 在 2026-12-14 已是 MST UTC−7，不能假设 UTC−8）：winter 固定 `2025-12-15`（周一，PST UTC−8），summer 固定 `2025-07-14`（周一，PDT UTC−7）；不与 UTC−7 golden 数字混用。
- Fixture 更新：只允许为 golden #6 补充合成数据：`glm-5.3-flash` 模型 + `opencode-go/glm-5.3-flash` offering（base input `0.15` / cache_read `0.03` / output `0.5`、allowance `60`、windows 空，SPEC 附录 A）+ 一条 `selected: true`、`match: exact`、score 落在 standard `[30,45)` 的合成 evidence；不得改 `catalog/` 生产数据；补后 T03 golden 必须保持不变（`0.005484`/`0.332`/Go `15.4785%`/Plus `7.7393%`/PAYG `$9.9452`）。

**验收项：**
- [x] reference week（2026-12-14 周）投影/跨午夜切分/跨周回绕正确；`share_base = 1 - Σ share_w`，partition 覆盖 active profile；未改 T02 catalog 窗口校验
- [x] `effective_multiplier = share_base × 1 + Σ share_w × multiplier_w` 按 SPEC §4.1 作用于 offering 全部 token 价格；无窗口/无重叠 multiplier=1
- [x] IANA 时区处理正确，`internal/domain` 内含 `time/tzdata`；`Etc/GMT+7`、`Etc/GMT-8`、`America/Vancouver` 可用
- [x] golden #6：fixture 固定 UTC−7 工作日 09–18 → share_w 0、multiplier 1、DeepSeek list `$0.005484` 且 daily 选 DeepSeek；`Etc/GMT-8` 工作日 09–18 → share `7/9`、multiplier `16/9`、DeepSeek `$0.009749333` 且 daily 选 GLM-5.3-Flash（burn `0.0094%` vs `0.009749%`）；T03 其它 golden 不变
- [x] DST：`America/Vancouver` winter `2025-12-15`（PST UTC−8）→ 本地 09–18 = UTC 17:00–次日 02:00，每周重叠 4h/45h → share_w `4/45`、multiplier `49/45`、DeepSeek list `0.0059714666…`；summer `2025-07-14`（PDT UTC−7）→ UTC 16:00–次日 01:00 无重叠 → multiplier 1、list `0.005484`；断言两季不同且不与 UTC−7 golden 混用
- [x] fixture 仅补上述合成 glm-5.3-flash 数据；`catalog/` 生产数据未改；覆盖上述行为的测试

### Verification

```bash
gofmt -l .        # 必须无输出
go vet ./...
go test -count=1 ./...
```

Go 1.27.5 在 `~/.local/bin/go`。

**Status:** done — 验证：`gofmt -l .` 无输出、`go vet ./...` 通过、`go test -count=1 ./...` 通过；独立代码审查 `reviewer-hy4-flash`：阻断/应修均为无（4 条非阻断建议记录：ListCost 双路径注释、projectTimeProfile 可拆 helper、DST 转换日边界、导出面收敛）。

## 峰值场景、三态 fit、瓶颈与窗口容量

**What to build:** 可选的 peak scenario 语义（沿用 T02 校验）、三态 fit（`yes|no|unknown`）、`FitScope`、瓶颈判定、每任务窗口容量、混合任务检查与平均价估计 warning，并把规则 A verdict 接到三态 fit。

**Blocked by:** 时间画像与价格窗口加权

**技术选型、范围与 API 边界：**
- 计算只在 `internal/domain/`（纯标准库）；不改 `internal/catalog` 校验逻辑（`peaks` 非负、≤ `per_month`、未知 task 的校验已在 `business.go`/`LoadWorkload` 实现，T07 只复用并补测试，不在 domain 重复实现）；不改 `catalog/` 生产 YAML；不改 T06 的 `timeprofile.go` 投影/multiplier 与 golden #6；不碰 `cmd/`/`internal/cli/`（CLI 输出渲染归 T10/T11/T13）；不实现 T08 质量选择/敏感性；运行时不得联网。
- `Setup` / `Result` API 扩展（字段名与类型固定）：
  - `Setup.Fit string`：`yes|no|unknown`
  - `Setup.FitScope string`：`all_checked_limits|monthly_only|no_limits|blocked|no_eligible`
  - `Setup.WindowFit *bool`：`nil` 当无 peaks 或 PAYG 无 limits；有 peaks 时按 5h/7d 是否都过为 true/false
  - `Setup.LimitChecks []LimitCheck`：`LimitCheck{Span string; BurnPct float64; LimitPct float64; Ratio float64; Checked bool; Passed bool}`；`30d` 始终检查（上限 100%），`5h`/`7d` 仅在提供 peaks 时检查（`limit_pct` 取自 `plan.Meter.Limits`，Go/Plus 为 5h=20、7d=50、30d=100）
  - `Setup.Bottleneck *Bottleneck`：`Bottleneck{Window string; BurnPct float64; LimitPct float64; Ratio float64}`，取已检查 limit 中 `burn_pct / limit_pct` 最大者；PAYG/no_eligible 为 nil；无 peaks 时仍为 30d（monthly only）
  - `Setup.WindowCapacity []TaskCapacity`：`TaskCapacity{Task string; Span string; Kind string; Count *int64}`；`Kind` 为 `finite|infinite|unmetered`；`Count` 仅 finite 非 nil（公式 `floor(limit_pct/100 × allowance / list_cost)`，`list_cost` 用 T06 time-weighted list cost）；unmetered offering `Kind=unmetered`；`list_cost=0` 且 allowance>0 `Kind=infinite`
  - 混合任务：按 `workload.peaks` 声明的计数计算各 span 的峰值 burn/limit 检查（与 `LimitChecks`/`Bottleneck` 同源，不虚构峰值频率）；无 peaks 时只给每任务单独容量，不编造混合比例。
- Fit 语义（SPEC §4.2/§6.3）：
  - 无 eligible task：`Fit=no`、`FitScope=no_eligible`，不参与推荐
  - PAYG 可行：`MonthlyFit=true`、`WindowFit=nil`、`Fit=yes`、`FitScope=no_limits`、无 bottleneck/capacity（无 meter）
  - metered plan：`MonthlyFit = monthly_burn_pct ≤ 100%`；`WindowFit` 在提供 peaks 时为 `peak_burn_pct(5h) ≤ 20% && peak_burn_pct(week) ≤ 50%`，无 peaks 为 nil；任一已检查 limit 失败 → `Fit=no`、`FitScope=blocked`（overage block）；已检查 limit 全过且有 peaks → `Fit=yes`、`FitScope=all_checked_limits`；monthly 过但无 peaks → `Fit=unknown`、`FitScope=monthly_only`
- Verdict 规则 A 更新：`recommended_subscription` 从只按 `MonthlyFit` 改为按三态 `Fit`/`FitScope`——先取 `Fit=yes` 的 subscription 中 actual cost 最低；没有则取 `Fit=unknown` 中 actual cost 最低并产生 warning；再没有为 null；`cheapest_overall` 取 `Fit=yes` setup 与可行 PAYG setup 中 actual cost 最低（tie-break 保持不变）。
- Peak 输出标注：由 `internal/domain` 写入 `Result.Warnings`/`Verdict.Warnings`（含字符串 `count-only, average-priced estimate`；无 peaks 时含 `peaks not provided` / `fit=unknown (monthly only)` 语义 warning），CLI 渲染归 T10/T11。

**验收项：**
- [x] 沿用 `LoadWorkload` 的 peaks 业务校验；补不可能场景（5h hard=40 且 monthly hard=25、负值、未知 task）的负向断言；不在 domain 重复实现
- [x] 三态 fit/FitScope/WindowFit/LimitChecks/Bottleneck 字段与上述类型一致；bottleneck ratio 保留全精度；无 peaks 时 `Fit=unknown`、`FitScope=monthly_only`，不写无条件 fit
- [x] WindowCapacity 按 `TaskCapacity{Task,Span,Kind,Count}` 表示有限值/∞/unmetered；limit_pct 从 plan.Meter.Limits 取（5h=20/7d=50/30d=100）；使用 T06 time-weighted list cost；混合任务使用声明 peaks，不虚构峰值频率
- [x] Verdict 按三态 fit 执行规则 A（fit=yes 优先、否则 fit=unknown 加 warning、否则 null；cheapest_overall 含可行 PAYG）
- [x] peak warnings 写入 domain Result/Verdict Warnings，含 `count-only, average-priced estimate`
- [x] golden #7：**新增独立 peak fixture/合成用例，不改共享 `testdata/golden/fixture.yaml`**：hard `per_month=100`、`five_hours=40`、`week=40`；Kimi monthly `55.333%`、5h `22.133%`（>20%）、week `22.133%`（<50%）→ `Fit=no`、`WindowFit=false`、`FitScope=blocked`、bottleneck 5h ratio `1.10665`；无 peaks 时 `Fit=unknown`/`monthly_only`，window capacity 5h=36、week=90、month=180
- [x] T03/T06 原有 golden 全部不变（`0.005484`/`0.332`/Go `15.4785%`/Plus `7.7393%`/PAYG `$9.9452`/UTC+8/`16/9`/Vancouver DST 等）；覆盖上述行为

### Verification

```bash
gofmt -l .        # 必须无输出
go vet ./...
go test -count=1 ./...
```

Go 1.27.5 在 `~/.local/bin/go`。

**Status:** done — 验证：`gofmt -l .` 无输出、`go vet ./...` 通过、`go test -count=1 ./...` 通过；独立代码审查 `reviewer-hy4-flash` 发现 1 条应修（`Compute` 文档注释过时）→ 同 worker 更新注释 → 复审通过；5 条非阻断建议记录（循环合并、applyMeteredFit 拆分、warning 文案、no_eligible WindowFit、compareEpsilon 命名）。

## 质量证据选择、分档与质量敏感性

**What to build:** 在 `internal/domain/` 实现完整质量证据选择与分档规则、variant 匹配、harness 标注、rank 数据排序及“最便宜 excluded 候选”的敏感性输出，禁止静默取最大值；为 T10/T11/T12 提供稳定的 domain 类型与排序数据。

**Blocked by:** 月度成本、烧池与自动分配引擎 + 第一批 golden

**技术选型、范围边界与 API 契约：**
- 计算只在 `internal/domain/`（纯 Go 标准库、不新增依赖）；不碰 `cmd/`、`internal/cli/`；不改 `internal/catalog` 既有校验（`business.go` 已校验 bands ordered/gapless、每模型恰好一条 selected、score∈[0,100]；T08 复用，不重复实现；仅允许按 fixture 条款更新 `internal/catalog/fixture_test.go` 的 model/offering 计数断言与 `glm-5.3` evidence 记录数断言，以及更新 `internal/catalog/snapshot_domain_test.go` 中 Go daily 期望为 `glm-5.3-flash`——因生产 Go variant 1214 对 fixture 1017 evidence 按 T08 规则 mismatch→unrated）；不改 `catalog/` 生产数据（保持 4 个 YAML、无 quality.yaml）；不实现 CLI 命令或 flag（`--all`/`--quality`/`--allow-unrated`/`--include-free`/`--allow-training` 归 T10/T11/T13），不实现 T12 的陷阱 warnings 规则；运行时不得联网。
- **ADR-0018 红线**：不嵌入/不分发任何第三方质量分数；测试与 golden 数值只能是合成/示例值，不得写入真实/第三方质量分数；`fixture.yaml` 的合成值覆盖 GLM-5.3 40.1、Kimi 48.6、MiniMax M3 unrated（Step 5 Preview 仅作为合成 mismatch 用例在测试内存中构造，不写入 `fixture.yaml` 或仓库数据）；Step 5 Preview 分数不得继承给 `step-5`（golden #3）。
- 与 T03/T06/T07 已锁定 golden 不冲突且保持不变：`0.005484`/`0.332`/Go `15.4785%`/Plus `7.7393%`/PAYG `$9.9452`/UTC+8 `16/9`/Vancouver DST/peak golden #7。
- 类型契约（字段名/类型固定，供 T10/T11/T12 使用）：
  - `TaskAssignment` 增加 selected evidence 字段：`QualityHarness string`、`QualityVariant string`、`QualityMatch string`、`QualitySource string`、`QualitySourceURL string`、`QualityMeasuredAt string`（或等价子结构，但须稳定暴露同一组字段），供 `--explain` 与 JSON 读取。
  - `ExcludedCandidate{Task, PlanID, OfferingID, ModelID, ModelName, Reason string; ListCostUSD, BurnFraction, BurnPct, EffectiveCostUSD float64; SelectedOfferingID string; CostRatio float64; CostBasis string}`：`CostBasis` 为 `burn` 或 `list_cost`；excluded 成本/burn 分母 ≤ epsilon 时 `CostRatio=0`（明确 sentinel，避免除零/Inf 进 JSON）；`Reason` 枚举固定为 `below_floor|unrated|promo|training|unmetered`。
  - `Sensitivity{Task, PlanID string; Excluded []ExcludedCandidate}` 挂到 `Result.Sensitivity []Sensitivity`（每个 task × plan 一条，按 plan 与 task 顺序稳定排序）；`Excluded` 至少保留最便宜 excluded 候选（同成本按模型名、offering id 确定性 tie-break），并覆盖 SPEC §6.2/golden #5 需要的 below_floor 与 unrated 两类。
  - `RankRow{Task, PlanID, OfferingID, ModelID, ModelName string; ListCostUSD, BurnFraction, BurnPct, EffectiveCostUSD float64; QualityBand string; QualityScore float64; QualityHarness string; Status string}` 与 `RankRows(task string) []RankRow`（或等价导出函数）：默认只返回 eligible 且已按 SPEC §6.2 排序；`Status` 空串表示 eligible，`--all` 用状态枚举 `unrated|promo|train_on_data|unmetered|below_floor` 由同一分类 helper 提供。
- 选择与匹配语义（SPEC §4.4/§5.5）：
  - 每个模型/offering 消费恰好一条 `selected: true` evidence；selection 优先级可测：variant 精确匹配优先 → 其次 `harness == "opencode"` → 否则经 review 的独立记录（显式 `selected: true`）；**禁止按 score 大小静默取 max**；alternates 不参与 eligibility。
  - 每个 offering 按自身 `variant`/`provider_model_id` 映射到 evidence：`evidence.match != exact` 一律 unrated；`match == exact` 时还需 variant 与 offering `variant` 对应（大小写与空格/连字符/下划线分隔归一后相等，不做模糊别名），否则按 `mismatch` → unrated 并 warning。T04 中 Go `deepseek-v4.1-flash` variant `deepseek-v4.1-flash-1214` 与 Console `...-1017` evidence 为 mismatch→unrated，不得回改 T04 数据。
  - bands 默认值 `frontier 55 / strong 45 / standard 30 / basic 0`（`internal/config.DefaultQualityBands()` 已提供）；可来自本地 quality 文件且 ordered/gapless 覆盖 0–100；task `quality_floor` 驱动 eligible set（band 不低于 floor）。
  - 排除原因分类与优先级固定：`promo` > `training` > `unmetered`（仅 metered plan 且 `allowance_usd: null`；PAYG 的 null allowance 不是 unmetered）> `unrated`（缺失/unknown/mismatch/variant 不一致）> `below_floor`；T03 自动分配仍排除 promo/train_on_data/unmetered/unrated/below_floor。
- Harness 与敏感性文案：
  - 已选 evidence 的 harness 不等于 `opencode` 时，标注必须使用精确文本 `score measured in X; may differ from OpenCode`（写入 `Result.Warnings`/`Verdict.Warnings`，同时 assignment 暴露 harness X）。
  - “成本差”口径：metered plan 用 selected 与 excluded 的 `burn_fraction` 比值（`CostBasis="burn"`，golden #5 的 `5.9×`/`7.3×` 即 hard burn 比），PAYG 用 list cost 比值（`CostBasis="list_cost"`）。
  - 文案只允许 `selected model costs X× as much` 或 `burn is X× higher`（域层提供可格式化的结构化字段，CLI 渲染归 T11），不写 `X× cheaper`，不暗示订阅账单省了钱。
- rank 排序（SPEC §6.2）：按 `effective_cost` 升序；同值依次按 burn（`burn_fraction`）、list cost、模型名、plan id、offering id；浮点比较沿用 `compareEpsilon`。
- Fit/verdict 语义沿用 T03/T06/T07，不改 T03/T06/T07 golden；warning 去重沿用现有 `computeVerdict`/`Compute` 方式。
- Fixture 变更条款：只允许为 golden #5 向 `testdata/golden/fixture.yaml` 补合成数据——`minimax-m3` model + `opencode-go/minimax-m3` offering（input 0.3 / cache_read 0.06 / output 1.2、allowance 60、windows 空、promo/train_on_data/contributor=false、无 evidence=unrated），以及 `glm-5.3` 的 alternate evidence（`harness` 非 opencode、score 46、`match: exact`、`selected: false`，保留原 OpenCode 40.1 `selected: true`）；允许仅更新 `internal/catalog/fixture_test.go` 的断言：model/offering 计数由 4/10 更新为 5/11，且 `glm-5.3` evidence 记录数断言接受 2 条并仍校验唯一 selected 记录为 OpenCode 40.1（测试断言，非 `business.go` 校验逻辑）；另允许更新 `internal/catalog/snapshot_domain_test.go` 的 Go daily 期望为 `glm-5.3-flash`（生产 Go `deepseek-v4.1-flash` variant 1214 对 fixture 1017 evidence 按 T08 规则 mismatch→unrated，仅测试期望，不改 T04 数据）；不得改 `catalog/` 生产数据；补后 T03/T06/T07 golden 必须保持不变。
- `match=unknown`/`mismatch` 或 variant 不一致的 offering 按 unrated 排除并产生 warning（文案自定，但必须包含模型/offering 与原因）。

**验收项：**
- [x] 每个模型/offering 消费恰好一条 `selected: true`；selection 顺序（exact variant → OpenCode harness → 经 review 独立记录）可测且不按 score 取 max；alternates 不参与 eligibility
- [x] `match` 为 `unknown`/`mismatch` 或 variant（归一后）与 offering 不一致时按 unrated 处理并产生 warning；T04 Go deepseek 1214 对 1017 evidence 为 mismatch→unrated、Step 5 Preview 合成分数不继承给 `step-5`：两项均以内存构造的合成 quality + 生产 catalog 快照验证，不改 `fixture.yaml`、不回改 T04 数据
- [x] bands 默认 `frontier55/strong45/standard30/basic0`，ordered/gapless 覆盖 0–100 且可由本地 quality 文件调整；task quality floor 驱动 eligible set
- [x] harness 不等于 OpenCode 时精确输出 `score measured in X; may differ from OpenCode`，selected harness 可被 assignment/explain/JSON 读取
- [x] rank 数据按 effective cost 升序，同值按 burn、list cost、模型名、plan id、offering id；默认只含 eligible；状态分类 helper 覆盖 `unrated|promo|train_on_data|unmetered|below_floor`
- [x] 每个 task × plan 输出最便宜 excluded 候选、原因（below_floor/unrated/promo/training/unmetered）与成本差；`CostBasis` 为 burn（metered）或 list_cost（PAYG）；文案只写 `selected model costs X× as much` 或 `burn is X× higher`，不写 `X× cheaper`
- [x] golden #5：GLM-5.3=40.1 OpenCode standard、Kimi=48.6 strong；hard 下 Kimi selected costs `5.9×` as much as GLM-5.3（below floor）、`7.3×` as much as MiniMax M3（unrated，`0.076%` burn）；合成 OpenCode 40.1 vs 其他 harness 46 仍选 40.1（standard），禁止静默取 max；sensitivity 同时列出两类原因
- [x] fixture 仅补上述 minimax-m3 与 glm-5.3 alternate 合成数据，且仅更新 `internal/catalog/fixture_test.go` 断言（计数 5/11；`glm-5.3` evidence 2 条且唯一 selected 为 OpenCode 40.1）与 `internal/catalog/snapshot_domain_test.go` 的 Go daily 期望（改为 `glm-5.3-flash`，因生产 Go variant 1214 mismatch→unrated）；`catalog/` 生产数据未改（仍 4 个 YAML，无 quality.yaml）；T03/T06/T07 原有 golden 全部不变
- [x] 覆盖上述行为的测试；`gofmt -l .`、`go vet ./...`、`go test -count=1 ./...` 通过

### Verification

```bash
gofmt -l .        # 必须无输出
go vet ./...
go test -count=1 ./...
```

Go 1.27.5 在 `~/.local/bin/go`。

**Status:** done — 验证：`gofmt -l .` 无输出、`go vet ./...` 通过、`go test -count=1 ./...` 通过；独立代码审查 `reviewer-hy4-flash` 发现 1 条阻断（`snapshot_domain_test.go` 期望更新越出票面白名单，代码正确且必要）→ 编排者修订票面显式授权（`722ec33`）→ 复审核对「阻断已解除」；非阻断建议记录：`offeringQuality.evidence` 死字段、`computeSetup` 参数/职责偏多、枚举裸 string、selection priority 未含 match。实现：`internal/domain/quality.go`、`engine.go`（selected evidence 字段、`Sensitivity`、`RankRows`/`RankRowsAll`）；golden #5 hard Kimi 选中、GLM-5.3 below_floor 5.899×、MiniMax M3 unrated 7.281×；生产 snapshot 下 Go deepseek 1214 mismatch→unrated、Console 1017 匹配、Step 5 Preview 不继承。

## `init` 命令：presets / wizard / 原子写入

**What to build:** 端到端可用的 `quotasim init`：命名预设、简短 wizard、IANA 时区校验、拒绝意外覆盖与原子写入；生成并校验用户本地 `workload.yaml`。

**Blocked by:** 仓库脚手架、CLI 入口与许可证；JSON Schema 嵌入层 + frozen math fixture；本地质量证据契约与加载

**技术选型、范围边界与 API/行为契约：**
- 包边界：`internal/config` 负责 workload 构造（presets/wizard 数据模型）、默认路径解析（`os.UserConfigDir()`/XDG）、YAML 渲染与原子写入；`internal/cli` 只注册 cobra `init` 子命令、flag、wizard 提示与输出；生成内容在落盘前必须经 `internal/catalog.LoadWorkload`（YAML→JSON→schema + business 校验）。不改 `internal/catalog`、`internal/domain`、`cmd/`；不引入新依赖（沿用 cobra/yaml.v3/jsonschema）。
- 范围边界：不实现 `compare`/`rank` 及其 flag（`--quality`/`--config`/`--catalog`/`--plan`/`--json`/`--explain`/`--all` 归 T10/T11/T13）；**只写 `workload.yaml`，不创建/不写 `quality.yaml`**；不联网；不实现 `catalog-sync`/live drift。
- `time/tzdata`：T06 将其放在 `internal/domain`；init 路径必须自带 blank import（放 `internal/config` 或 `internal/cli`），保证独立构建/Windows 下 IANA 时区校验可用。
- CLI 语法与语义（SPEC §6/§7）：
  - `quotasim init [--preset light|typical|heavy] [--yes] [--force] [--dir DIR]`
  - `--preset` 直接用该预设月度计数、跳过 wizard（等效非交互，无需再给 `--yes`）；未知 preset 报错并列出 `light|typical|heavy`，exit 1。
  - `--yes` 接受全部默认（非交互）：预设默认 `typical`（300 daily + 25 hard），时区取有效系统 IANA zone 否则 `UTC`，active hours 默认工作日 09:00–18:00，省略 peaks。
  - 无 `--preset` 且无 `--yes` 时运行 wizard；若 stdin 不是 TTY（无法交互）则报错并提示使用 `--yes`/`--preset`，exit 1，不得挂起或静默接受默认值。
  - `--force` 仅用于覆盖已存在目标；无 `--force` 且目标 `workload.yaml` 已存在：拒绝覆盖、stderr 提示、exit 1（exit 2 保留给“无可行 setup”，init 不使用）。
  - `--dir DIR` 仅覆盖目录，目标固定为 `DIR/workload.yaml`；目录不存在时 `os.MkdirAll(dir, 0o755)`；支持相对/绝对路径；覆盖检查针对该目标路径。默认路径为 `os.UserConfigDir()/quotasim/workload.yaml`（Windows 用 `os.UserConfigDir()`）。
  - 输出流与退出码：下一步提示写 stdout；时区回退 warning 与错误写 stderr；init 退出码只用 0（成功）/1（配置/数据错误或拒绝覆盖/取消）。
- 生成内容契约（可测）：
  - `version: 1`；`quality.benchmark: aa-coding-agent@2.1`；`quality.accept_sources: [independent]`；`time_profile.active_hours: [{days: [mon,tue,wed,thu,fri], start: "09:00", end: "18:00"}]`；`time_profile.timezone` 写有效 IANA 名，回退固定为 `"UTC"`（`Local`/无效/空视为无效）。
  - presets 月度计数：light = 100 daily + 8 hard；typical = 300 daily + 25 hard；heavy = 800 daily + 60 hard。
  - token profile 固定：daily `input_tokens=40000`、`output_tokens=6000`、`cache_hit_rate=0.7`、`quality_floor=standard`；hard `input_tokens=120000`、`output_tokens=20000`、`cache_hit_rate=0.5`、`quality_floor=strong`。
  - presets 与 `--yes` 省略 `peaks`（不写该字段）。
  - wizard 最多 4 问：①时区（默认有效系统 IANA 否则 UTC）；②daily 每工作日任务数（默认 14）；③hard 每月任务数（默认 25）；④可选 peaks（留空/`none` 省略）。daily 月计数 = 每工作日任务数 × 22（精确整数乘法，无取整）；键入非负整数（0 合法），负数/非数字/溢出报错并重新提示；EOF/Ctrl-C 中止，不写盘，exit 1。若提供 peaks，counts 必须为各自 `≤ per_month` 的非负整数，否则报错并重新提示；最终仍复用 `LoadWorkload` 业务校验。
  - 输出为带注释的 YAML（ADR-0015：commented workload）：至少包含固定头部/字段说明的 `#` 注释行，同时能被 `LoadWorkload` 正常加载；字段顺序稳定、无时间戳/随机内容，便于测试断言。
  - 写入前必须先渲染成 YAML 字节并通过 `catalog.LoadWorkload`；校验失败不得创建/修改目标文件、不得破坏已有文件。wizard 通过注入的 stdin/stdout（cobra `SetIn`/`SetOut` 或接收 answers 的纯函数）测试，不依赖真实 TTY。
  - 原子写入：在目标同目录 `os.CreateTemp` 写满→close→`os.Rename` 替换；文件权限 `0o644`；任一步失败清理临时文件并保留旧文件。
- 下一步提示：成功后在 stdout 打印 `quotasim compare` 及本地质量证据默认路径提示（复用 `config.DefaultQualityPath()`，如 `~/.config/quotasim/quality.yaml`，Windows 用 `os.UserConfigDir()`），说明仓库不分发质量数据、需用户自行提供本地文件（ADR-0018），且 init 不创建该文件。
- Fixture/测试边界与红线：禁止改 `testdata/golden/fixture.yaml`、`catalog/` 四个生产 YAML、SPEC/CONTEXT/ADR；init 不引入新 golden 数字；测试只用 `t.TempDir()` + `t.Setenv("XDG_CONFIG_HOME"/"HOME"/"APPDATA")` 重定向，禁止写真实用户配置目录；如需样例只允许新增 `testdata` 下合成 workload 样例（仅示例值，不嵌真实质量分数）。

**验收项：**
- [x] 支持 `init [--preset light|typical|heavy] [--yes] [--force] [--dir DIR]`；未知 preset/未知 flag/无 TTY 未 `--yes` 均 exit 1 且不写文件
- [x] presets：light = 100 daily + 8 hard；typical = 300 + 25；heavy = 800 + 60；token profile 与 `quality` 字段符合上述契约
- [x] wizard 最多 4 问，“每工作日任务数 × 22”换算月度计数（整数、无取整）；`--preset`/`--yes` 跳过 wizard；`--yes` 默认 typical + 有效系统时区/UTC + 09–18 + 无 peaks；EOF/取消不写盘且 exit 1
- [x] 系统时区为有效 IANA zone 时使用，否则 warning（stderr）并回退 `"UTC"`；active_hours 默认工作日 09–18；init 路径自带 `time/tzdata` import
- [x] 默认写 `os.UserConfigDir()/quotasim/workload.yaml`，`--dir` 写 `DIR/workload.yaml`（目录自动创建）；已有文件不覆盖除非 `--force`（无 --force exit 1）；原子替换（同目录临时文件 + rename，0644，失败清理且保留旧文件）
- [x] 生成 YAML 带注释、字段顺序稳定，写入前通过 `LoadWorkload`（schema+business）校验；非法输入/校验失败不产生/不破坏目标文件
- [x] 成功后 stdout 打印 `quotasim compare` 与本地质量证据默认路径提示（仓库不分发质量数据、不创建 quality.yaml）
- [x] 不改 `testdata/golden/fixture.yaml`、`catalog/` 生产数据、`internal/catalog`/`internal/domain`；测试用临时目录与环境变量重定向，不写真实配置目录
- [x] 覆盖上述行为的测试；`gofmt -l .`、`go vet ./...`、`go test -count=1 ./...` 通过

### Verification

```bash
gofmt -l .        # 必须无输出
go vet ./...
go test -count=1 ./...
```

Go 1.27.5 在 `~/.local/bin/go`。收工 Status 按既有格式记录验证输出与独立审查结论。

**Status:** done — 验证：`gofmt -l .` 无输出、`go vet ./...` 通过、`go test -count=1 ./...` 通过；独立代码审查 `reviewer-hy4-flash`：阻断/应修均为无（5 条非阻断建议记录：覆盖检查/时区 warning 去重、RenderWorkload 写死 version、原子写未 fsync、取消时读协程残留/真实 SIGINT 未测、命名/preset 维护轻项）。实现：`internal/config/workload.go`（DefaultWorkloadPath/ParsePreset/PresetWorkload/NewWorkload/WorkloadFromWizard/RenderWorkload/SaveWorkload 原子写 + time/tzdata）、`internal/cli/init.go`、`internal/cli/root.go` 注册 init；只写 workload.yaml、不写 quality.yaml。

## `compare` 命令：表格、双判定、警告、`--plan`、`--explain`

**What to build:** 端到端 `quotasim compare`：读取本地 workload 与本地质量证据，比较三 plan（或 `--plan` 指定一个），输出紧凑人类表格、规则 A 双 verdict、警告、排序与 `--explain` 解释模式。

**Blocked by:** Catalog 快照：31 模型与 Go/Go Plus/Console PAYG offerings；本地质量证据契约与加载；时间画像与价格窗口加权；峰值场景、三态 fit、瓶颈与窗口容量；质量证据选择、分档与质量敏感性

**技术选型、范围边界与 API/行为契约：**
- 包边界：`internal/cli` 新增 `compare` 子命令与渲染（`root.go` 注册）；允许最小改动 `cmd/quotasim/main.go` 仅用于映射 CLI 退出码 0/1/2（`cli.Execute`/typed exit error，不改变其他行为）。复用 `internal/catalog`（`LoadWorkload`、`LoadQualityFile`、`LoadEmbeddedSnapshot`）、`internal/config`（`DefaultWorkloadPath`、`DefaultQualityPath`、`DefaultQuality`、`DefaultQualityBands`）、`internal/domain`。不碰 `internal/catalog` 既有校验/四个生产 YAML、`testdata/golden/fixture.yaml`、`catalog/`、SPEC/CONTEXT/ADR。不新增大依赖；表格用纯标准库手工对齐或现有等价方式（稳定列宽、无颜色、TTY 无关）。
- 范围边界：本票只做 `compare` 人类输出（表格/verdict/warnings/explain）与数据加载；不实现 `--json`、`--catalog DIR`、`--config` 之外的 `rank` flag（`--json` 与 `--catalog DIR` 归 T13，`rank --all` 归 T11）；不实现陷阱检测/错误加固（T12 陷阱 warnings 与 promo/training/unmetered 警告归 T12；stale `verified_at` >30 天、`effective_until` 过期、“expiry not published”、`cache_read` 校验错误加固归 T13，但 T10 必须原样渲染 domain 已产生的 warning）；不嵌入/不写任何质量数据（ADR-0018）；不联网、不 `git push`。
- CLI：`compare [--plan go|go-plus|payg] [--explain] [--include-free] [--allow-training] [--allow-unrated] [--quality FILE] [--config FILE]`（`--json`、`--catalog DIR` 留给 T13）。未知 flag/多余位置参数/cobra 错误 → stderr + exit 1；未知 `--plan` 报错并列出 `go|go-plus|payg`，exit 1。
- 加载契约：
  - workload：`--config FILE` 指定则读该文件，否则 `config.DefaultWorkloadPath()`；`catalog.LoadWorkload` 校验；默认路径缺失/不可读/非法 → stderr + exit 1。
  - catalog：`catalog.LoadEmbeddedSnapshot()`（本地嵌入快照，运行时零联网）。
  - quality：`--quality FILE` 显式指定则必须存在/可读/通过 `LoadQualityFile`（schema+business）；缺失/不可读/非法/benchmark 非 `aa-coding-agent@2.1` → stderr + exit 1。未给 `--quality` 时读 `config.DefaultQualityPath()`：文件不存在 → 在 warnings 中列默认路径 + 使用 `config.DefaultQuality()`（空 evidence + 默认 bands，全部 unrated）继续运行；文件存在但合法且 `evidence: {}` → 成功 + 空 evidence warning；零字节/缺必填字段/非法 schema/business/benchmark 不符 → exit 1。明确“为空”二义性：缺字段或零字节=非法 exit 1，合法 `evidence: {}`=空证据 warning。绝不写 quality.yaml、绝不编造分数。
- 可见性/强制 flag 语义：
  - compare 输出是 plan 级表格，没有 offering 列表；`--include-free` 与 `--allow-training` 按 SPEC §6 接受但仅控制 offering 可见性，在 compare 中不改变 assignment/表格行/verdict/warnings（unmetered 永不参与 burn 排名）。
  - `--allow-unrated` 通过 additive API `domain.ComputeOptions{AllowUnrated bool; PlanIDs []string}` + `domain.ComputeWithOptions(in, opts)` 生效（`Compute(in)` 等价默认选项，T03/T06/T07/T08 golden 不变）：`AllowUnrated=true` 允许 unrated offering 进入 eligible set 并强制标记为 `QualityBand="unrated"`、`QualityScore=0`、tie-break 低于所有有分 band，产生 `--allow-unrated` 警告；promo/train_on_data/unmetered 仍不参与；unmetered 永不算 burn 排名。
  - `--plan` 映射 `go→opencode-go`、`go-plus→opencode-go-plus`、`payg→opencode-console`，通过 `PlanIDs` 仅评估/保留该 plan，规则 A verdict 只在该子集上重算（非空 plan 列表）。
- 输出流与退出码：stdout 输出 verdict、表格、warnings、explain；stderr 仅错误/flag 错误。退出码：0 成功（含仅 warning）；1 配置/数据错误（默认/显式 workload 缺失或非法、显式 quality 缺失/不可读/非法、未知 flag/`--plan`、benchmark 不符等）；2 无任何可行 setup（`recommended_subscription=null` 且 `cheapest_overall=null`，仍完整输出 verdict/表格/warnings）。
- Verdict 契约（SPEC §6.1/ADR-0011）：
  - plan 展示名固定为 `opencode-go→OpenCode Go`、`opencode-go-plus→Go Plus`、`opencode-console→Console PAYG`（与 SPEC §6.1 sample 对齐，不用 `Plan.Name` 全称）。
  - 金额格式 `$` + 最多 2 位小数并去尾零（10→`$10`、40→`$40`、9.9452→`$9.95`）；百分比 1 位小数（15.478533→`15.5%`、1.1725→`1.2%`）。
  - 首行固定格式：`Verdict: Cheapest point estimate: <display or none> <money>. Cheapest fitting subscription: <display or none> <money><summary>.`；`recommended_subscription` 非 null 时必带括号 summary：有 peaks 时 ` (monthly <pct>, 5h <pct>; <bottleneckLabel> is the tightest checked limit)`，无 peaks（fit=unknown）时 ` (monthly <pct>; monthly is the tightest checked limit)`。`none` 时省略括号与金额；无可行 setup 两段均为 `none`。
  - `recommended_subscription=null` 但 `cheapest_overall` 非 null 时输出 warning 说明主推荐回落 cheapest overall；不隐藏 PAYG 更便宜的事实。规则 A/排序沿用 domain。
- 表格契约：
  - 表头上方先 verdict；警告在表格之后。列顺序固定 `PLAN`、`ACTUAL $/MO`、`FIT`、`BOTTLENECK`、`ASSIGNMENT`；纯文本、无颜色、列宽稳定。
  - `ACTUAL $/MO`：金额无 `$`（10/40/9.95）；`FIT`：`Fit=yes→yes`、`Fit=no` 且 `FitScope=no_eligible→no (no eligible model)`、`Fit=no` 且 `blocked→no (blocked)`、`Fit=unknown` 且 `monthly_only→unknown (monthly only)`；无 peaks 不得显示 `yes`。
  - `BOTTLENECK`：metered 且提供 peaks 时 `<label> <pct>`，label `30d→monthly`、`7d→weekly`、`5h→5h`；metered 且无 peaks（`WindowFit=nil`、`FitScope=monthly_only`）时按 SPEC §6.1 显示 `monthly only`（不写数字）；PAYG/no_eligible/无 bottleneck 显示 `—`。golden 覆盖有/无 peaks 两种显示。
  - `ASSIGNMENT`：按 workload task 顺序 `task=<Model Name>` 以 `, ` 连接；未分配 task 显示 `task=no eligible model`。
  - 行排序：先 `fit=yes`、再 `fit=unknown`、最后 `no`；同组 actual cost 升序；再 total burn 升序（metered 用 `Setup.MonthlyBurnPct`，PAYG 不参与 total burn tie-break）；再 plan id 升序。
- Warnings 契约：表格后输出到 stdout，去重且保持稳定顺序，每行以 `Warning: ` 前缀；T10 负责渲染/覆盖：domain `Result/Verdict.Warnings`（含无 peaks `fit=unknown`、peak `count-only, average-priced estimate`、harness `score measured in X; may differ from OpenCode`、cache_read null、unrated variant mismatch）、默认 quality 文件缺失警告（列路径 + 全部 unrated）、空 evidence 警告、`--allow-unrated` 强制加入警告、`recommended_subscription=null` 回落警告、v0.1 不答项固定行（`Ollama`、annual terms、`payg overflow`、`Go Teams`、multi-source quality、`catalog-sync`）。T12 后续把陷阱/promo/training/unmetered 警告接入同一区块；T13 后续接入 stale/effective_until/expiry 与 JSON；T10 不重复实现这些检测。
- `--explain` 契约：在表格后（warnings 之前）展开每个 retained plan × task：`list_cost_usd`、`burn_pct`（PAYG 显示 `—`）、`effective_cost_usd`、`per_month`（来自 `TaskAssignment`）；时间信息：`timezone`、`reference_week=2026-12-14`、active hours 与对 selected offering 调用 `domain.ComputeTimeWeighting(offering, workload.TimeProfile, domain.ReferenceWeekMonday())` 得到的 `multiplier`、`share_base`、与 `price_schedule.windows` 对齐的 `share_w`；quality evidence：selected local evidence 的 band/score/harness/variant/match/source/source_url/measured_at（来自 assignment/本地文件；`--allow-unrated` 分配时标注 `unrated`，缺失字段显示 `—`，不编造分数）。
- 测试/golden 边界：golden 使用 frozen fixture + 固定 UTC−7 + 固定 `ReferenceWeekMonday()`，通过可注入输入/loader 或 temps fixture 文件测试；可新增 CLI 输出 golden snapshot 文件（`testdata/golden/` 下合成输出），不得修改共享 `fixture.yaml`、`catalog/` 生产数据或 domain 既有 golden；如 SPEC §6.1 sample 与当前 domain 行为有数字漂移，按当前 domain 行为重算 golden，不得为凑样例改 domain/生产数据。测试使用 `t.TempDir()` + `t.Setenv("XDG_CONFIG_HOME"/"HOME"/"APPDATA")` 重定向，禁止写真实配置目录；不嵌入/不写任何真实第三方质量分数。

**验收项：**
- [x] 默认比较 Go / Go Plus / Console PAYG；`--plan go|go-plus|payg` 仅保留对应 plan 并在该子集重算规则 A verdict；未知 plan 报错列出可用值 exit 1
- [x] 输出顺序：verdict 在表格上方，同时打印 `Cheapest point estimate` 与 `Cheapest fitting subscription`，不隐藏 PAYG 更便宜；plan 展示名/金额/百分比/舍入/括号 summary/null 文案符合上述契约
- [x] 表格列 PLAN、ACTUAL $/MO、FIT、BOTTLENECK、ASSIGNMENT；FIT 呈现 `yes|no (blocked)|no (no eligible model)|unknown (monthly only)`；无 peaks 不写 `yes`；PAYG bottleneck 显示 `—`；排序符合 fit 分组→actual→total burn（PAYG 跳过）→plan id；纯文本稳定列宽
- [x] 规则 A：`fit=yes` 最便宜订阅；否则 `fit=unknown` 最便宜并 warning；否则 null + 回落 warning；`cheapest_overall` 含可行 PAYG；无任何可行 setup 时两推荐字段 null、exit 2 且仍输出 verdict/表格/warnings
- [x] Warnings：表格后 stdout `Warning: ` 前缀、去重稳定；覆盖 domain warnings（无 peaks/fit=unknown、peak count-only、harness 非 OpenCode、cache_read null、variant mismatch）、默认 quality 缺失 path、空 evidence、`--allow-unrated`、sub 回落、v0.1 不答项；T12/T13 未实现的陷阱/stale 检测不伪造
- [x] `--explain` 展开 task list/burn/effective/per_month、timezone/reference week/multiplier/share_base/window share_w（来自 `ComputeTimeWeighting`）、selected local quality evidence 字段；不编造缺失字段，PAYG burn 显示 `—`
- [x] `--quality FILE`：默认 `config.DefaultQualityPath()` 缺失 → warning + `DefaultQuality()` 全 unrated 继续（`--allow-unrated` 可强制）；合法 `evidence:{}` → 空 evidence warning；显式 `--quality` 缺失/不可读/非法/benchmark 不符/零字节/缺字段 → exit 1；不写 quality.yaml、不嵌入第三方分数
- [x] `--config FILE` 覆盖 workload 路径；默认 workload 缺失/非法 → exit 1；`--include-free`/`--allow-training` 在 compare 中不改变 assignment/表格/verdict/warnings；`--allow-unrated` 强制 unrated 加入并标记，promo/train/unmetered 不参与、unmetered 永不 burn 排名
- [x] stdout/stderr 分流与退出码 0/1/2 可用（含 `cmd/quotasim/main.go` 最小退出码映射）；golden 对照 SPEC §6.1 sample（verdict 文案、Go/Go Plus/PAYG 行与 assignment，frozen fixture 固定 UTC−7）
- [x] 不改 `testdata/golden/fixture.yaml`、`catalog/` 生产数据、domain 既有 golden、上游文档；测试用临时目录/环境变量重定向；覆盖上述行为；`gofmt -l .`、`go vet ./...`、`go test -count=1 ./...` 通过

### Verification

```bash
gofmt -l .        # 必须无输出
go vet ./...
go test -count=1 ./...
```

Go 1.27.5 在 `~/.local/bin/go`。收工 Status 按既有格式记录验证输出与独立审查结论。

**Status:** done — 验证：`gofmt -l .` 无输出、`go vet ./...` 通过、`go test -count=1 ./...` 通过；独立代码审查 `reviewer-hy4-flash`：阻断/应修均为无（5 条非阻断建议记录：`floatEqual` 与 domain 重复、`runCompare` 偏长可拆分、`formatAmount`/`formatFloat` 的 `-0` 分支不可达、`verdictCost` nil 回落静默返回 0、`verdictSummary` 缺 5h limit 时默认 0）。实现：`internal/cli/compare.go`（compare/加载/verdict/表格/warnings/explain/退出码）、`internal/cli/compare_test.go`、`cmd/quotasim/main.go`（`ExitError` 0/1/2 映射）、`internal/domain/engine.go`/`quality.go`（additive `ComputeOptions{AllowUnrated,PlanIDs}` + `ComputeWithOptions`/强制 unrated 标记）、`testdata/golden/compare_{default,plan_go,no_peaks}.txt`、`root.go` 注册 compare。

## `rank` 命令：合格排序、`--all`、过滤器、next excluded

**What to build:** 端到端 `quotasim rank --task <name>`：按任务质量门槛排 eligible 模型，`--all` 展示全部与状态，并列出当前 task 每个 plan 的全部 excluded 候选及原因；支持 `--plan` 子集、可见性/强制 flags、`--quality FILE`、`--config FILE`。

**Blocked by:** Catalog 快照：31 模型与 Go/Go Plus/Console PAYG offerings；本地质量证据契约与加载；质量证据选择、分档与质量敏感性；`compare` 命令：表格、双判定、警告、`--plan`、`--explain`（复用/抽取其 CLI helpers 与退出码模式）

**技术选型、范围边界与 API/行为契约：**
- 包边界：`internal/cli` 新增 `rank` 子命令与渲染（`rank.go` 及测试），`root.go` 注册；允许从 `compare.go` 抽取共享的 CLI 内部 helper（如 `internal/cli/helpers.go`）并保持 T10 三份 compare golden（`compare_default/no_peaks/plan_go.txt`）与 T10 行为字节级不变。复用 `internal/catalog`（`LoadWorkload`、`LoadQualityFile`、`LoadEmbeddedSnapshot`）、`internal/config`（`DefaultWorkloadPath`、`DefaultQualityPath`、`DefaultQuality`）、`internal/domain`（`ComputeWithOptions`、`ComputeOptions{AllowUnrated,PlanIDs}`、`Result.RankRows(task)`、`Result.RankRowsAll(task)`、`Result.Sensitivity`、`ExcludedCandidate`、`RankRow` 及其排序；现有 domain API 已足够，不改 `internal/domain`）。不改 `cmd/quotasim/main.go`（现有 `exitCode`/`ExitError` 已支持 0/1/2；rank 仅用 0/1）。不改 `internal/catalog` 既有校验/四个生产 YAML、`internal/config` 既有行为、`testdata/golden/fixture.yaml`、`catalog/`、domain 既有 golden、SPEC/CONTEXT/ADR/docs/AGENTS/tickets。不新增大依赖；表格用纯标准库手工对齐（复用 `renderAlignedRows`），稳定列宽、无颜色、TTY 无关。
- 范围边界：本票只做 `rank` 人类输出与数据加载；不实现 `--json`、`--catalog DIR`（归 T13）；不实现陷阱检测/promo/training/unmetered 额外 warning（T12，后续接入同一 warning 区块；本票只渲染 domain 已有 warning 并输出敏感性 excluded 候选）；不实现 stale `verified_at` >30 天、`effective_until` 过期、“expiry not published” 检测（T13，本票原样渲染 domain 已产生的 warning）；不改 compare 输出/verdict；不嵌入/不写任何质量数据（ADR-0018）；不联网、不 `git push`。
- CLI：`rank --task <name> [--plan go|go-plus|payg] [--all] [--include-free] [--allow-training] [--allow-unrated] [--quality FILE] [--config FILE]`（`--json`、`--catalog DIR` 留给 T13）。
  - `--task` 必填，值域取加载后的 `workload.tasks` 名称（如 daily/hard），大小写敏感精确匹配，不做别名/前缀；缺失或未知 → stderr `Error: ...`（未知时列出当前 workload 可用 task 名，缺失时也列可用值）并 exit 1。
  - `--plan` 单值，映射完全复用 `mapPlanFlag`（`go→opencode-go`、`go-plus→opencode-go-plus`、`payg→opencode-console`）；未知值报错列出 `go|go-plus|payg`，exit 1；重复传入按 pflag 标准最后一次生效。通过 `ComputeOptions.PlanIDs` 仅计算/保留该 plan 的 RankRows 与 Sensitivity。
  - 未知 flag、多余位置参数、cobra flag 解析错误 → stderr `Error: ` + exit 1（复用 compare 的 `SetFlagErrorFunc`/Args 校验模式）。
- 加载契约（与 T10 对齐）：
  - workload：`--config FILE` 指定则读该文件，否则 `config.DefaultWorkloadPath()`；`catalog.LoadWorkload` schema+business 校验；默认/显式缺失、不可读、非法 → stderr `Error: ` + exit 1。
  - catalog：`catalog.LoadEmbeddedSnapshot()`（本地嵌入快照，运行时零联网）。
  - quality：`--quality FILE` 显式指定必须存在/可读/通过 `catalog.LoadQualityFile`（schema+business）；缺失/不可读/非法/benchmark 非 `aa-coding-agent@2.1`/零字节/缺必填字段 → stderr + exit 1。未给 `--quality` 时读 `config.DefaultQualityPath()`：文件不存在（`errors.Is(err, fs.ErrNotExist)`）→ warnings 中列默认路径 + 使用 `config.DefaultQuality()`（空 evidence + 默认 bands，全部 unrated）继续运行，`--allow-unrated` 可强制；文件存在且合法但 `evidence: {}` → 成功 + 空 evidence warning；零字节/缺必填字段/非法 schema/business/benchmark 不符 → exit 1。合法 `evidence: {}` 与非法“缺字段/零字节”必须区分。绝不写 quality.yaml、绝不嵌入或编造分数。
- 可见性/强制 flag 语义：
  - `--allow-unrated` 与 T10 走同一 `domain.ComputeOptions.AllowUnrated`：允许 unrated offering 进入 eligible set，强制标记 `QualityBand="unrated"`、`QualityScore=0`、tie-break 低于所有有分 band，并产生 domain `--allow-unrated` warning；promo/train_on_data/unmetered 仍排除；unmetered 永不参与 burn 排名。
  - `--include-free` / `--allow-training` 严格 display-only，不改变 `domain.ComputeWithOptions` 的输入/选项、eligible 集合、排序、敏感性或 burn 排名，也不让 unmetered 参与 burn 排名。其唯一效果是 rank 表格可见行：
    - 默认（无 `--all`、无这两个 flag）：仅显示 `Result.RankRows(task)`（eligible），顺序即 domain 返回顺序。
    - `--all`：显示 `Result.RankRowsAll(task)` 全部状态行，并追加 `STATUS` 列；顺序即 domain 返回顺序，CLI 不重排、不重分类。
    - 未给 `--all` 时，`--include-free` 额外显示 `StatusPromo` 与 `StatusUnmetered` 行，`--allow-training` 额外显示 `StatusTrainOnData` 行；两者可叠加；表格行为 `Result.RankRowsAll(task)` 按允许状态过滤后的稳定顺序（domain 顺序），且只要出现非 eligible 行就追加 `STATUS` 列（即 `--all` 或任一可见性 flag 生效时都有 STATUS 列）。STATUS 列取值：eligible（`Status==""`）显示 `—`，excluded 显示 `RankRow.Status` 字面值 `unrated|promo|train_on_data|unmetered|below_floor`；状态由 domain `classifyOffering` 固定优先级（promo>training>unmetered>unrated>below_floor）决定，不存在组合状态，CLI 不得重算。
- 输出流、空行与退出码：stdout 依序输出 header、表格、next-excluded/敏感性行（若有）、warnings（若有），相邻非空区块间恰好一个空行，无尾部空行；stderr 仅错误/flag 错误，错误以 `Error: ` 前缀。退出码仅 0（成功，含仅 warning）/1（所有配置/数据/flag 错误：缺失或未知 `--task`、未知 `--plan`、未知 flag/多余位置参数、workload 缺失/不可读/非法、显式 quality 缺失/不可读/非法/benchmark 不符等）；rank 无 exit 2（无可行 setup 是 compare verdict 语义），`cmd/quotasim/main.go` 无需改动。
- 表头/表格契约（SPEC §6.2）：
  - 首行固定 `TASK <task> — quality floor: <floor> (AA Coding Agent Index 2.1)`，其中 `<task>` 为 `--task` 值，`<floor>` 为加载后该 task 的 `quality_floor`；版本文案由加载 quality 的 benchmark `aa-coding-agent@2.1` 对应固定显示 `AA Coding Agent Index 2.1`（v0.1 唯一合法 benchmark）。表头不输出 plan；plan 由 PLAN 列体现。
  - 列顺序固定：`MODEL`、`PLAN`、`LIST $/TASK`、`BURN/TASK`、`EFFECTIVE $/TASK`、`QUALITY (harness)`；当 `--all` 或可见性 flag 生效时在末尾追加 `STATUS`。
  - `MODEL` 使用 `RankRow.ModelName` 原值（不改写，如 fixture 中 `MiniMax-M3` 不改为 `MiniMax M3`）；`PLAN` 展示名固定 `opencode-go→Go`、`opencode-go-plus→Go Plus`、`opencode-console→Console PAYG`（对齐 SPEC §6.2 sample 的 `Go`；compare 的 `OpenCode Go` 展示名保持不变）。
  - 数值格式：`LIST $/TASK` 与 `EFFECTIVE $/TASK` 不带 `$`，最多 4 位小数并去尾零/尾点（0→`0`；如 `0.332`、`0.0553`、`0.188`、`0.0456`）；`BURN/TASK`：metered 固定 3 位小数百分比（如 `0.553%`、`0.076%`、`0.094%`），PAYG 显示 `—`（不得渲染 `0.000%`），PAYG 的 effective cost=list cost；`QUALITY (harness)` 固定 `<band> (<harness>)`，其中 band 取 `QualityBand`，空则显示 `unrated`，harness 取 `QualityHarness`，空则显示 `—`；不显示 score、不编造。`STATUS` 按上文映射。
  - 行排序完全沿用 domain `RankRows`/`RankRowsAll` 的顺序（effective cost 升序，再 burn、list cost、模型名、plan id、offering id，浮点 epsilon）；CLI 不重新排序。
- 敏感性行契约：对每个 plan（`result.Sensitivity` 中按 domain 稳定顺序，且经 `--plan` 子集过滤；仅当前 `--task`）按 domain 返回顺序输出 `Sensitivity.Excluded` 中**全部** excluded 候选（不筛选/不重排、覆盖每种 reason 与最便宜候选；空列表则不输出该 plan 的行），每条候选一行，行首加 `[<plan display>] ` 以区分多 plan（plan display 同上）：
  - `unrated`：`[<PLAN>] Next excluded: <Model> (unrated) — <list> list, <burn> burn; selected model costs <ratio>× as much.`
  - `below_floor`：`[<PLAN>] Below floor: <Model> (<band>) — <list> list, <burn> burn; selected model costs <ratio>× as much; <task> requires <floor>.`
  - `promo`：`[<PLAN>] Promo: <Model> (promo) — <list> list, <burn> burn; selected model costs <ratio>× as much.`
  - `training`：`[<PLAN>] Training: <Model> (training) — <list> list, <burn> burn; selected model costs <ratio>× as much.`
  - `unmetered`：`[<PLAN>] Unmetered: <Model> (unmetered) — <list> list, <burn> burn; selected model costs <ratio>× as much.`
  - 其中 `<list>` 用上述金额格式（无 `$`）；`<burn>` 按 CostBasis：`burn` 用 3 位小数百分比，`list_cost`（PAYG）显示 `—`；`<ratio>` 为 `CostRatio` 固定 1 位小数（如 `7.3×`、`5.9×`），文案固定 `selected model costs X× as much`，绝不写 `X× cheaper`/暗示账单省钱；`<band>` 来源为 `Result.RankRowsAll(task)` 中同 `Task`/`PlanID`/`OfferingID` 的 `RankRow.QualityBand`（`ExcludedCandidate` 无此字段，不改 `internal/domain`；为空则显示 `unrated`）；`CostRatio<=0` sentinel（无 selected 或分母 ≤ epsilon）时省略 `; selected model costs ... as much` 子句（below_floor 仍保留 `; <task> requires <floor>.`）。`Excluded` 为空的 plan 不输出该行。
- Warnings 契约：在敏感性行后输出到 stdout，去重并保持稳定顺序，每行 `Warning: ` 前缀；复用 T10 `mergeWarnings`/`appendWarningsUnique`/`v01NotAnsweredWarnings` 逻辑：合并 domain `Result.Warnings` 与 `Result.Verdict.Warnings`（含 peak `count-only, average-priced estimate`、harness `score measured in X; may differ from OpenCode`、cache_read null、variant mismatch、unrated variant mismatch、`--allow-unrated` 强制加入等）、默认 quality 缺失（列路径+全部 unrated）、空 evidence、v0.1 不答项 6 行（Ollama、annual terms、payg overflow、Go Teams、multi-source quality、catalog-sync）。rank 不输出 compare 的 verdict 回落 warning；T12 的陷阱/promo/training/unmetered 警告与 T13 的 stale/effective_until/expiry 本票不伪造，但预留同一 warnings 区块供其后续接入。
- 测试/golden 边界：测试注入仿 `compareDeps` 的 `rankDeps`（`loadSnapshot`/`loadWorkload`/`loadQuality`/`defaultWorkloadPath`/`defaultQualityPath`）并用 cobra `SetOut`/`SetErr` 重定向 stdout/stderr；golden 使用 frozen fixture + 固定 UTC−7 + 固定 `domain.ReferenceWeekMonday()`；允许新增 `testdata/golden/rank_*.txt` 合成输出 golden（含默认 hard、`--plan` 子集、`--all`/可见性 flag、敏感性与 warnings）。不得修改共享 `testdata/golden/fixture.yaml`、`catalog/` 生产数据、domain 既有 golden、上游文档；若 SPEC §6.2 sample 与当前 domain/fixture 有数字/名称漂移（已知：fixture 模型名为 `MiniMax-M3` 而 sample 写 `MiniMax M3`；sample 的 list `0.0456`/`0.188` 与 burn/ratio 以 domain 实测为准），按当前 domain 行为重算合成 golden 并在票面/golden 中记录，不得为凑样例改 domain/生产数据。golden #5/#8 的 `--all` promo/train_on_data/unmetered 状态若共享 fixture 无对应 offering，允许在测试内用合成 in-memory/temp fixture 覆盖（不写共享 fixture、不嵌真实质量分）。测试使用 `t.TempDir()` + `t.Setenv("XDG_CONFIG_HOME"/"HOME"/"APPDATA")` 重定向，禁止写真实配置目录；不嵌入/不写任何真实第三方质量分数。

**验收项：**
- [x] `rank --task <name>` 必填且值域为 workload tasks，大小写精确；缺失/未知 task 报错（列出可用值）stderr + exit 1；未知 flag/多余位置参数/cobra 错误 stderr `Error: ` + exit 1
- [x] `--plan go|go-plus|payg` 复用映射（go→opencode-go、go-plus→opencode-go-plus、payg→opencode-console），未知值报错列出可用值 exit 1；仅保留该 plan 的 RankRows 与 Sensitivity
- [x] 默认仅显示 eligible 行，顺序完全沿用 domain `RankRows`（effective cost→burn→list cost→模型名→plan id→offering id，epsilon）；表头 `TASK <task> — quality floor: <floor> (AA Coding Agent Index 2.1)`；列 `MODEL PLAN LIST $/TASK BURN/TASK EFFECTIVE $/TASK QUALITY (harness)`；PLAN 显示 Go/Go Plus/Console PAYG；数量/百分比/PAYG `—`/QUALITY 格式符合契约
- [x] `--all` 显示 `RankRowsAll` 全部状态行并追加末尾 `STATUS` 列（eligible 显示 `—`，excluded 字面 `unrated|promo|train_on_data|unmetered|below_floor`，单一状态由 domain 决定，不重排/不重分类）
- [x] `--include-free` 仅增加 StatusPromo/StatusUnmetered 可见行、`--allow-training` 仅增加 StatusTrainOnData 可见行（仅影响表格可见行与 STATUS 列，不改变 ComputeOptions/eligible/排序/敏感性/burn，unmetered 永不 burn 排名）；`--allow-unrated` 经 `ComputeOptions.AllowUnrated` 强制加入并标记 unrated/score 0、tie-break 最低、产生 warning，promo/train/unmetered 仍排除
- [x] `--quality FILE`：默认 `config.DefaultQualityPath()` 缺失 → warning（列路径）+`DefaultQuality()` 全 unrated 继续（`--allow-unrated` 可强制）；合法 `evidence:{}` → 空 evidence warning；显式 `--quality` 缺失/不可读/非法/benchmark 不符/零字节/缺字段 → exit 1；不写 quality.yaml、不嵌入第三方分数
- [x] `--config FILE` 覆盖 workload 路径；默认/显式 workload 缺失或非法 → stderr + exit 1；stdout/stderr 分流；退出码仅 0/1（无 exit 2），`cmd/quotasim/main.go` 无需改动
- [x] 表后按 plan 顺序为当前 task 输出 `Sensitivity.Excluded` 全部候选行（保持 domain 顺序、不筛选/不重排）：`[PLAN] Next excluded: ...`（unrated）、`[PLAN] Below floor: ... requires <floor>.`、Promo/Training/Unmetered 前缀；金额/burn/ratio（1 位小数）/cost basis/sentinel 省略与 "selected model costs X× as much" 文案符合契约，不写 cheaper；below_floor 的 `<band>` 取自同 task/plan/offering 的 `RankRow.QualityBand`（空→unrated）
- [x] warnings 表格/敏感性行后 stdout `Warning: ` 前缀、去重稳定；覆盖 domain warnings（含 fixture peaks 与 harness 警告）、默认 quality 缺失、空 evidence、`--allow-unrated`、v0.1 不答项；T12/T13 未实现的 trap/stale/expiry 检测不伪造
- [x] goldens #5/#8：按 frozen fixture+固定 UTC−7+ReferenceWeekMonday 输出全部 excluded 行；断言其中包含 GLM-5.3 below floor（standard、5.9×）与 MiniMax M3 unrated（0.076% burn、7.3×）行（其余 excluded 行按 domain 顺序确定性输出），不静默筛掉任何 reason；允许新增 `testdata/golden/rank_*.txt`；不改共享 `fixture.yaml`、`catalog/` 生产数据、domain 既有 golden、上游文档；如 SPEC §6.2 sample 有漂移按 domain 实测重算 golden 并记录
- [x] 测试覆盖默认/--plan/--all/可见性 flags/--allow-unrated/--quality 各分支/--config/未知 task/plan/flag、STATUS 各状态（含合成 promo/train_on_data/unmetered 用例）、敏感性各 reason/无 selected/sentinel、warnings/paths/exit codes/streams、T10 golden 与行为在 helper 抽取后不变；用 `t.TempDir()` + `t.Setenv` 重定向不写真实配置；`gofmt -l .`、`go vet ./...`、`go test -count=1 ./...` 通过

### Verification

```bash
gofmt -l .        # 必须无输出
go vet ./...
go test -count=1 ./...
```

Go 1.27.5 在 `~/.local/bin/go`。收工 Status 按既有格式记录验证输出与独立审查结论。

**Status:** done — 验证：`gofmt -l .` 无输出、`go vet ./...` 通过、`go test -count=1 ./...` 通过；独立代码审查 `reviewer-hy4-flash`：阻断/应修均为无（3 条非阻断建议记录：`formatRankCost` 与 `formatAmount` 尾零处理重复可抽公共函数、`rankPlanDisplayName` 与 `planDisplayName` switch 可合并映射表、compare/rank 错误包装样板可统一但收益有限）。实现：`internal/cli/rank.go`（rank 子命令/加载/行可见性/表格/敏感性/warnings/0-1 退出码）、`internal/cli/helpers.go`（从 compare.go 抽取共享 helpers，T10 三份 compare golden 与行为不变）、`internal/cli/rank_test.go`、`internal/cli/compare.go` 适配、`internal/cli/root.go` 注册 rank、`testdata/golden/rank_{hard,hard_all,hard_plan_go,hard_plan_payg}.txt`；未改 `main.go`/domain/catalog/config/共享 fixture/生产数据。

## 陷阱检测 warnings

**What to build:** 扫描 catalog 全部 offering 的陷阱检测规则，并把这些结构化 warning 接入 `compare`/`rank` 的人类输出 warnings 区块；检测不得改变自动分配、eligible 集合、排序或成本数值；warnings 数据结构与稳定顺序供 T13 后续 JSON 序列化（T12 不实现 JSON 输出字段）。

**Blocked by:** `compare` 命令：表格、双判定、警告、`--plan`、`--explain`（已 done）；`rank` 命令：合格排序、`--all`、过滤器、next excluded（已 done）；Catalog 快照、本地质量证据、质量敏感性/rank 数据（已 done）

**技术选型、范围边界与 API/行为契约：**
- 包边界：在 `internal/domain` 新增 `traps.go`（纯标准库）实现陷阱检测；不改 `Compute`/`ComputeWithOptions` 的返回值、不在其中自动附带 trap warnings（保持 T01–T11 domain 契约与既有 golden 不变）。CLI 在 `ComputeWithOptions` 之后调用 `DetectTraps`，仅允许改 `internal/cli/compare.go`、`rank.go`、`helpers.go` 的 warnings 合并/渲染接入（`root.go` 无需改，除非必要）。不改 `cmd/quotasim/main.go`、`internal/catalog` 既有校验/四个生产 YAML、`internal/config`、`internal/domain` 既有成本/质量/排序数值逻辑、共享 `testdata/golden/fixture.yaml`、`catalog/`、domain 既有 golden、SPEC/CONTEXT/ADR/docs/AGENTS/tickets。无新依赖；不嵌入第三方质量分；不联网、不 `git push`。
- 范围边界：T12 只做检测与 compare/rank 人类输出 warnings 接入；不实现 `--json`、`--catalog DIR`（归 T13）；不实现 stale `verified_at` >30 天、`effective_until` 过期、“expiry not published” 检测/错误加固（归 T13，本票原样渲染 domain 已有 warning）；不改 compare/rank 的 verdict、表格、assignment、RankRows、Sensitivity 行及其排序/数值（只 additive trap warnings）；术语定义以 SPEC §4.6/§8 为准，不改 CONTEXT.md。
- 导出 API：
  ```go
  type TrapWarning struct {
      Rule string
      PlanID string
      OtherPlanID string
      OfferingID string
      OtherOfferingID string
      ModelID string
      ModelName string
      OtherModelID string
      OtherModelName string
      Task string
      Reason string
      Ratio float64
      ListCostUSD float64
      OtherListCostUSD float64
      BurnPct float64
      OtherBurnPct float64
      AllowanceUSD float64
      OtherAllowanceUSD float64
      UnitAllowanceUSD float64
      OtherUnitAllowanceUSD float64
      Message string
  }
  func DetectTraps(in Input) []TrapWarning
  ```
  `Rule` 常量固定为 `same_price_lower_allowance`、`sticker_vs_burn`、`dominated_offering`、`go_plus_unit_value`、`offering_flag`；主 offering 由 `OfferingID`/`ModelID`/`ModelName`/`PlanID` 表示，对照 offering 由 `Other*` 字段表示；各规则字段赋值：same price = 低 allowance 方为主、数值为两方 allowance/burn、`Ratio=高 allowance/低 allowance`；sticker vs burn = 低 list/高 burn 方为主、数值为两方 list/burn、`Ratio=主方 burn/对照方 burn`；dominated = 被支配方为主、对照为 dominator、`Task` 空；go plus = Go Plus offering 为主、Go offering 为对照、`PlanID=opencode-go-plus`、`OtherPlanID=opencode-go`、`UnitAllowanceUSD`/`OtherUnitAllowanceUSD` 为两方 per-plan-dollar 值、`Ratio=PlusUnit/GoUnit`、`Task` 空；offering flag = 该 offering 为主、`Reason=promo|training|unmetered`、`Task` 空、`Other*` 空；不适用字段为空/0。`Message` 为规范化人类文案（不含 `Warning: ` 前缀，由 CLI 加）；返回结果按固定顺序排序：rule 枚举顺序（同上）→ `PlanID` → `Task` → `OfferingID` → `OtherOfferingID` → `OtherPlanID` → `Reason`，重复运行稳定；字段/顺序稳定供 T13 后续序列化，T13 只序列化不重实现检测。
- 检测范围：`DetectTraps(in)` 扫描 `in.Offerings.Offerings` 全部 offering（所有 plan，含 unrated/promo/train_on_data/unmetered/被质量过滤的 offering），task profiles 取 `in.Workload.Tasks`，使用 `in.Plans`、`in.Quality`、`in.Workload` 及固定 `ReferenceWeekMonday()`/同一时间加权口径；不依赖 CLI flags，不修改输入或既有计算结果，不改变自动分配/eligible/RankRows/RankRowsAll/Sensitivity/burn 排名。`--plan` 子集：检测内部仍全量扫描，CLI 用共享 helper 按 retained plan ID 集合过滤展示（warning 可见当且仅当 `PlanID` retained 且 `OtherPlanID == "" || OtherPlanID` retained；无 `--plan` 时全部 retained）；`--quality` 缺失/空 evidence/`--allow-unrated`/`--include-free`/`--allow-training` 不改变检测算法与过滤（flags 只保留既有可见性/资格语义）。
- 合并顺序与输出：compare/rank 的 warnings 合并顺序固定为 `mergeWarnings(result.Warnings, result.Verdict.Warnings)` → trap messages（`DetectTraps` 顺序）→ CLI quality warnings（默认质量缺失/空 evidence）→ compare 回落 warning（仅 compare）→ `v01NotAnsweredWarnings()`，经 `appendWarningsUnique` 去重（保留首次出现）。warnings 区块位置不变（compare 表格/explain 后、rank 敏感性行后），stdout，每行 `Warning: <Message>`；stderr 仅错误/flag 错误；退出码不变（仅 warning 仍 0，compare 无可行 setup 仍 2，rank 仅 0/1）。T12 的 promo/training/unmetered warning 为 catalog 级每个 offering 一次，不按 task×plan 重复，文案与 T11 sensitivity excluded 行区分、不替代/不删除 T11 敏感性行。
- 数值格式辅助（`traps.go` 内固定实现）：`formatTrapUSD` = `$` + 最多 4 位小数去尾零/尾点（如 `$0.12`、`$0.1876`、`$15`、`$200`）；`formatTrapBurnPct`：`abs(pct) < 1` 用 `%.4f%%`，否则 `%.6f%%`（如 `0.0938%`、`0.2000%`、`1.250667%`）；`formatTrapRatio`：`abs(ratio) >= 10` 用 `%.3f`，否则 `%.4f` 去尾零/尾点，仅返回数值串不带 `×`（如 `13.333`、`2.1322`、`0.75`），消息模板负责加 `×`；所有数值内部保持全精度，仅在消息/字段显示时按上述规则格式化/舍入。
- 规则 same price, lower allowance（`same_price_lower_allowance`）：
  - 仅比较同一 plan（`offering.Plan` 相同）下不同 offering；`完整 price schedule 相同` = 有效 base token 价相等（`cache_read` nil 解析为 input 值，Input/Output/有效 CacheRead 用 `floatEqual` 相等）且 windows 数量相等（nil 与空切片均视为 0 项）、逐项按原顺序 `days` 切片元素逐一相等、`start`/`end` 相等、`multiplier` 用 `floatEqual` 相等。
  - 两侧均为 metered 且 `AllowanceUSD != nil && > 0`；取高/低 allowance，allowance 相等则跳过；仅当 `low/high <= 0.5 + compareEpsilon` 时对低 allowance offering 告警；对 `in.Workload.Tasks` 每个 task 用同一时间加权 list cost 计算 burn_pct = 100*list/allowance，ratio = 高 allowance / 低 allowance（等于低 allowance 方 burn / 高 allowance 方 burn）；`Task` 为该 task；一对 offering 每 task 一条，不做双向重复。
  - 消息固定：`same price, lower allowance: <LowerModel> (<PlanID>, <task>) burn <lowerBurnPct> vs <HigherModel> <higherBurnPct>; allowance <lowerUSD> vs <higherUSD> (<ratio>×)`；golden #2 用合成 in-memory/temp fixture（不改共享 fixture/生产 YAML）：GLM-5.4 allowance 15 vs GLM-5.3 200、hard 下 burn `1.250667%` vs `0.0938%`、ratio `13.333×`；GLM-5.4 无 exact evidence→unrated 只出现在 `--all`/RankRowsAll 与 trap warning 中，不进入 eligible/自动分配。
  - 边界：allowance nil/≤0、未计量/PAYG、同 offering、allowance 比值 >0.5、schedule 任一项不等/windows 顺序或内容不同均不告警。
- 规则 sticker vs burn（`sticker_vs_burn`）：
  - 同一 plan 下两个 offering 均为 metered 且 allowance >0；对 `in.Workload.Tasks` 每个 task 用时间加权计算 list cost 与 burn_fraction=list/allowance；无序 pair 中一方 list cost 严格更低（`!floatEqual` 且 `<`）且 burn_fraction 严格更高（`!floatEqual` 且 `>`）时，对该“低 list/高 burn”一方告警；`Ratio` = 其 burn_fraction / 另一方 burn_fraction（等同于 effective unit cost 比）；PAYG/unmetered/allowance nil/≤0 跳过；扫描包含 unrated/被过滤的 offering。
  - 消息固定：`sticker vs burn: <Model> (<PlanID>, <task>) has lower list <modelList> than <OtherModel> <otherList> but higher burn/effective unit cost: <modelBurnPct> vs <otherBurnPct>, <ratio>× higher`；必须明确写 `burn/effective unit cost`，绝不写 `actual bill cheaper`/`cheaper`/暗示实际账单省钱；golden #3 用合成 in-memory/temp fixture（不改共享 fixture/生产 YAML）：Step 5 vs GLM-5.3 hard list `$0.12` vs `$0.1876`、burn `0.2000%` vs `0.0938%`、ratio `2.1322×`；Step 5 Preview variant mismatch→unrated 不继承 Preview 分数、非 hard eligible，但仍参与全量扫描。
  - 边界：list 相同/burn 相同/一方 list 更低但 burn 不更高/另一方非 metered/allowance nil/≤0 跳过；每 qualifying pair 每 task 一条，稳定排序。
- 规则 dominated offering（`dominated_offering`）：
  - 同一 plan 且该 plan metered（`Plan.Meter != nil`），两 offering allowance 均 >0；B 支配 A 当且仅当对 `in.Workload.Tasks` 所有 task：B 的 time-weighted list cost ≤ A（`floatEqual` 或更小）、B allowance ≥ A、B quality band ≥ A band；且至少存在一项严格改善（某 task list 严格更低，或 allowance 严格更高，或 band 严格更好），避免完全相同 offering 相互支配。
  - band 由同一 `in.Quality` 经 `evaluateOfferingQuality(offering, offering.Model, in.Quality, noopWarning)` 计算，以 `bandMatched` 区分 matched/unrated（`!bandMatched` 含无 exact evidence、match 非 exact、variant mismatch、无 band、`bandIdx=-1`；force-unrated 的 `bandIdx=bandCount` 同样视为 unrated），matched 的 `bandIdx` 为 `in.Quality.Bands` 数组下标（数组靠前更优，`bandIdx` 越小越好）。`B band ≥ A band` 明确定义为：B unrated 且 A matched → false；B matched 且 A unrated → true；两者都 unrated → true；两者都 matched → `B.bandIdx <= A.bandIdx`。严格 band 改善仅当 A unrated 且 B matched，或两者 matched 且 `B.bandIdx < A.bandIdx`；两者都 unrated 不构成严格 band 改善。不得直接用 `bandIdx` 比较而忽略 `bandMatched`。
  - 若 A 被多个 B 支配，取 `OfferingID` 字典序最小的 B 作为 dominator，仅按被支配 offering 输出一条（去重键 PlanID+OfferingID）；不删除/不改 assignment/不因 trap 排除；不受 task floor 或 `--plan` 检测阶段影响；包含 unrated/被过滤 offering。
  - 消息固定：`dominated offering: <DominatedModel> (<PlanID>) is dominated by <DominatorModel> by time-weighted list cost, allowance, and quality band across all task profiles; kept in catalog`；测试矩阵覆盖严格支配、完全相等不互告警、单 task 不满足、allowance 不满足、both-unrated 支配、unrated 被 matched 支配、多 dominator 选字典序最小。
- 规则 Go Plus unit value（`go_plus_unit_value`）：
  - plan price 取 `in.Plans` 的 `opencode-go`（10）与 `opencode-go-plus`（40），必须 >0；按同一 `ModelID` 配对 Go offering 与 Go Plus offering（同一 model 若同 plan 多 offering 则按 OfferingID 字典序取首个，确定性）；只要求双方 `AllowanceUSD != nil && >0`，unmetered/allowance nil/≤0/PAYG/Console/缺失配对跳过；promo/train_on_data offering 若 allowance >0 仍作为 catalog offering 参与数值检测（其 flag 另有 offering_flag warning）。
  - `unit_allowance = allowance / plan_price`；仅当 `PlusUnit < GoUnit`（严格超出 epsilon，1.0× 不告警）时告警；`Ratio = PlusUnit / GoUnit`（0.5×/0.75× 告警，1.0× 不告警）；按 model pair 一次输出。
  - 消息固定：`Go Plus unit value: <Model> Go Plus unit allowance is <ratio>× Go (<plusUnitUSD> vs <goUnitUSD> per plan dollar; allowance <plusUSD> vs <goUSD>)`；golden #4 用合成 fixture 覆盖 0.5×/0.75× 告警与 1.0× 不告警，并断言数值/文案；共享 fixture 的 deepseek/kimi/glm-5.3 100→200、60→120、200→400 将产生 0.5× warnings 落入更新后的 CLI golden。
  - 边界：Go 或 Plus 侧缺失/allowance nil/≤0/plan price ≤0/ratio 等于 1.0（epsilon 内）不告警；不按 plan 外/PAYG 配对。
- 规则 offering flag（`offering_flag`）：
  - 全 catalog 每个 offering 按固定优先级（与 `classifyOffering` 一致）输出一条：`Promo` → reason `promo`；否则 `TrainOnData` → reason `training`；否则当 plan metered（`Plan.Meter != nil`）且（`AllowanceUSD == nil || <= 0`）→ reason `unmetered`；PAYG offering 永不标 unmetered；不组合多个 reason，不按 task×plan 重复；不受 quality/`--include-free`/`--allow-training`/`--allow-unrated` 影响；不改变自动分配/burn 排名。
  - 消息固定：`offering flag: <OfferingID> (<ModelName>) is <promo|training|unmetered>; excluded from automatic assignment`；与 T11 敏感性 excluded 行文案区分、共存不重复；检测覆盖全 catalog（含被过滤/unrated offering）。
- Golden/测试边界与红线：
  - **显式授权更新现有 7 份 CLI golden 的 warnings 行**：`testdata/golden/compare_default.txt`、`compare_no_peaks.txt`、`compare_plan_go.txt`、`rank_hard.txt`、`rank_hard_all.txt`、`rank_hard_plan_go.txt`、`rank_hard_plan_payg.txt`。只允许按新合并顺序新增/调整 `Warning:` 行；所有非 warning 行（verdict、表格、assignment、RankRows、Sensitivity 行及排序与数值）必须保持字节级不变。共享 fixture 的现有 wiring 确认会触发 Go Plus unit value 0.5×（deepseek/kimi/glm-5.3）、sticker vs burn（hard GLM-5.3-Flash vs DeepSeek V4.1 Flash）与 dominated（minimax-m3 有两个合格 dominator：`opencode-go/deepseek-v4.1-flash` 与 `opencode-go/glm-5.3-flash`，按 OfferingID 字典序取 DeepSeek V4.1 Flash），无 same price 与 offering flag 命中；更新 golden 必须记录实际稳定行并断言无其他数值变化。
  - 新增 `testdata/golden/trap_*.txt` 合成 CLI 输出 golden（覆盖 compare 与 rank warnings 区块含五类规则、稳定顺序/去重），允许在测试内使用合成 in-memory/temp fixture 覆盖 golden #2/#3/#4 与 promo/train_on_data/unmetered 状态（参照 T11 golden #8），不修改共享 `testdata/golden/fixture.yaml`、`catalog/` 四 YAML、domain 既有 golden、上游文档；不嵌入/不写真实第三方质量分数；测试用 `t.TempDir()` + `t.Setenv("XDG_CONFIG_HOME"/"HOME"/"APPDATA")` 重定向，固定 UTC−7 + `domain.ReferenceWeekMonday()`。
  - 测试覆盖五类规则正反例/边界/去重/排序、compare 与 rank 双集成（stdout 位置/prefix/顺序/exit code/--plan 过滤）、既有 T01–T11 全量测试与 compare/rank 非 warning 输出不回归、TrapWarning 字段/顺序稳定可供 T13 序列化；`gofmt -l .`、`go vet ./...`、`go test -count=1 ./...` 通过。

**验收项：**
- [x] `internal/domain/traps.go` 新增纯标准库 `TrapWarning` 与 `DetectTraps(in Input) []TrapWarning`，不改 `ComputeWithOptions`/既有 domain 数值契约；CLI 在 compute 后调用并合并，`--plan` 仅过滤展示的 trap warnings（全量检测 + retained plan 引用规则），不改动自动分配/eligible/RankRows/Sensitivity/burn
- [x] same price lower allowance：同 plan 不同 offering、有效 price schedule（base 含 cache_read nil→input、windows 数量/顺序/days/start/end/multiplier）相同且 allowance 低/高 ≤0.5（+epsilon）时对低方按 task 输出；消息格式/值正确；golden #2 合成 fixture GLM-5.4 vs GLM-5.3 hard burn `1.250667%` vs `0.0938%`、ratio `13.333×`；GLM-5.4 unrated 仅出现在 `--all`/warning、不 eligible
- [x] sticker vs burn：同 plan、同 task、双方 metered allowance>0，list 更低且 burn_fraction 更高时告警；ratio=高 burn/低 burn；文案含 `burn/effective unit cost`、不写 cheaper/actual bill cheaper；golden #3 合成 fixture Step 5 vs GLM-5.3 hard list `$0.12` vs `$0.1876`、burn `0.2000%` vs `0.0938%`、ratio `2.1322×`；Step 5 Preview mismatch→unrated 不继承且不 eligible
- [x] dominated offering：同 plan metered 且 allowance>0；B 在所有 workload task 上 list≤A、allowance≥A、band≥A（按契约显式表用 `bandMatched` 判定：B unrated&A matched false / B matched&A unrated true / 双 unrated true / 双 matched `B.bandIdx<=A.bandIdx`）且至少一项严格改善（严格 band 项不含双 unrated）；多 dominator 取 OfferingID 字典序最小；标被支配但不删除/不改 assignment；消息格式正确；边界（严格/相等/单 task 失败/allowance 失败/unrated 对/多 dominator）测试覆盖
- [x] Go Plus unit value：`unit_allowance=allowance/plan_price`（plan price 10/40）；同 model Go/Plus 正 allowance 配对；仅 PlusUnit<GoUnit 时告警；0.5×/0.75× 告警、1.0× 不告警；ratio/文案/边界测试（含缺失/nil/≤0/PAYG/多 offering 确定性）；golden #4 通过
- [x] offering flag：全 catalog 每 offering 按 promo>training>unmetered 单一 reason 输出一次（PAYG 不 unmetered，不按 task×plan 重复）；`--include-free`/`--allow-training`/`--allow-unrated` 不改变检测/原因；文案与 T11 敏感性行区分；不改变自动分配/burn 排名
- [x] 数值格式/稳定排序/去重：USD 最多 4 位去尾零、burn pct (<1 4 位/≥1 6 位)、ratio (≥10 3 位/<10 最多 4 位去尾零) 与固定消息模板；TrapWarning 字段/顺序确定性且可供 T13 序列化
- [x] warnings 合并顺序固定为 domain/verdict warnings → trap messages → quality cli warnings → compare 回落 warning → v0.1 不答项；表格/敏感性行后 stdout、`Warning: ` 前缀、去重保序；stderr 仅错误；退出码保持不变（warning 不改 1/2）；rank 无 compare 回落 warning；T12 不实现 `--json`/`--catalog DIR`/stale/expiry 检测且不伪造它们
- [x] 显式授权且仅授权更新 7 份 compare/rank golden 的 warning 行（非 warning 行字节级不变）；共享 fixture 触发的 Go Plus unit value 0.5×、sticker vs burn hard GLM-5.3-Flash vs DeepSeek V4.1 Flash、dominated minimax 被 DeepSeek V4.1 Flash 支配（多 dominator 按 OfferingID 字典序）行准确记录；新增 `testdata/golden/trap_*.txt` 合成输出 golden
- [x] 测试用合成 in-memory/temp fixture 覆盖 golden #2/#3/#4 与五类规则正反例/边界/去重/compare+rank 集成；不改共享 `fixture.yaml`、`catalog/` 生产数据、domain 既有 golden、上游文档；不嵌真实第三方质量分；`t.TempDir()`+`t.Setenv` 重定向；`gofmt -l .`、`go vet ./...`、`go test -count=1 ./...` 通过且 T01–T11 既有行为/数值无回归

### Verification

```bash
gofmt -l .        # 必须无输出
go vet ./...
go test -count=1 ./...
```

Go 1.27.5 在 `~/.local/bin/go`。收工 Status 按既有格式记录验证输出与独立审查结论。

**Status:** done — 验证：`gofmt -l .` 无输出、`go vet ./...` 通过、`go test -count=1 ./...` 全部包 ok；独立代码审查 `reviewer-hy4-flash`：阻断/应修均为无（4 条非阻断建议记录：`DetectTraps` 可按五规则抽取 helper 降低函数长度、`trapDominates` 可加 `bandIdx >= len(in.Quality.Bands)` 防御未来 force-unrated 质量输入、`formatTrapUSD`/`formatTrapRatio` 与 CLI `formatAmount` 去尾零逻辑重复但跨包抽取收益有限、`traps_test.go` 可补 `DetectTraps(Input{})` 不 panic 断言）。实现：`internal/domain/traps.go`（`TrapWarning`/`DetectTraps` 五类规则、稳定排序、格式化 helper）、`internal/cli/helpers.go`（`retainedPlanIDs`/`filterTrapWarnings`）、`internal/cli/compare.go`/`rank.go`（compute 后检测与固定顺序 warnings 合并）、`internal/domain/traps_test.go`、`internal/cli/trap_test.go`、`testdata/golden/trap_compare.txt`/`trap_rank.txt`、7 份既有 compare/rank golden 仅追加 warning 行（非 warning 行字节级不变）、`internal/cli/rank_test.go` forbidden 列表适配；未改 `main.go`/catalog/config/共享 fixture/生产数据/domain 既有 golden/上游文档。

【图谱引导】本任务含代码结构判断（跨文件/调用关系/影响面）。先用 execute 调 codebase-memory-mcp：`await tools["codebase-memory-mcp"].search_graph({...})`；工具不在可见目录时先 `tools.search({query:"codebase-memory"})` 发现。
证据档默认 Verify（Scout 仅快速正查；负向/全量/死代码结论必须 check_index_coverage）。
汇报闸门：结构性结论要么走过图谱调用，要么写明 grep/read 已足够的**具体理由**；无理由裸声明视为未过闸。

## JSON 输出、校验错误与退出码加固

**What to build:** 为 `compare`/`rank` 提供稳定冻结的 `--json` 输出与 `--catalog DIR` 覆盖，补齐 stale/expiry/promo-expiry 警告与 offering 过期排除、校验错误/可用值提示、警告合并与退出码边界，并锁定 goldens #9/#10。

**Blocked by:** `compare` 命令（已 done）；`rank` 命令（已 done）；陷阱检测 warnings（已 done）；catalog 快照加载/校验（`LoadSnapshotDir` 已存在，已 done）；本地质量证据加载（已 done）

**技术选型、范围边界与 API/行为契约：**
- 包边界与所有权：
  - JSON 序列化在 `internal/cli` 新增 `json.go`（及测试），用显式 JSON view struct（`json` tag + 固定字段声明顺序）从 `domain.Result`/catalog 文档构造；不改 `domain.Result`/`Setup`/`Verdict`/`RankRow`/`Sensitivity`/`TrapWarning` 既有字段或为其加依赖；JSON 输出不改变计算、排序、推荐、assignment、数值、退出码判定。
  - `--catalog DIR` 复用 `internal/catalog` 已存在的 `LoadSnapshotDir(dir)`（T04 已实现），不重写加载/校验：compare/rank 增加 `--catalog` flag；deps 增加 `loadCatalogDir func(dir string) (*catalog.Snapshot, error)`（默认 `catalog.LoadSnapshotDir`）；`--catalog` 非空时调用它，未提供或空字符串时使用既有 embedded loader。必须读齐 `plans.yaml`/`models.yaml`/`offerings.go.yaml`/`offerings.console.yaml` 四文件并执行相同 schema+业务校验，错误包含 DIR 来源路径；不联网、不与默认/嵌入快照混合，可独立配合 `--quality`/`--config`/`--plan`/`--json`。
  - 时钟注入：compareDeps/rankDeps 增加 `now func() time.Time`，默认 `time.Now`；`generated_at` 固定用 `deps.now().UTC().Format(time.RFC3339)`；测试必须注入固定时间（共享 fixture 用其 `clock: 2026-12-14T00:00:00Z`），不得让 golden 依赖真实日期。stale/expiry 判定与 `generated_at` 使用同一个注入时钟。
  - 新鲜度检测落在 `internal/domain/freshness.go`（纯标准库，导出 `type CatalogFreshness struct { Offerings *catalog.Offerings; Warnings []string }` 与 `func EvaluateCatalogFreshness(plans *catalog.Plans, offerings *catalog.Offerings, now time.Time, retainedPlanIDs map[string]bool) (CatalogFreshness, error)`）；不修改 `Compute`/`ComputeWithOptions` 契约与数值逻辑，不重实现 T12 检测。CLI 流程固定：加载 snapshot → 由 `--plan` 得 retained plan 集合（无 `--plan` 为全部 plans/offerings 中的 plan）→ `EvaluateCatalogFreshness` → 用返回的 `Offerings` 构造 effective `domain.Input` 供 `ComputeWithOptions` 与 `domain.DetectTraps` 共同使用 → 过滤展示 warnings/JSON。过期 offering 在进入 Compute 与 DetectTraps 前从 effective offerings 中移除：不参与 assignment/eligible/RankRows/RankRowsAll/Sensitivity/burn/verdict/PAYG/`--all`/trap 检测/JSON rows/setups，只由过期 warning 报告；`DetectTraps` 仍扫描 effective input 中全部未过期 offering（含 unrated/promo/train_on_data/unmetered/被质量过滤），T12 检测范围/算法/文案不改。
- 新鲜度规则（`freshness.go`；日期格式 `YYYY-MM-DD` 按 UTC 解析，非法日期返回错误→exit 1；不修改输入）：
  - `verified_at` 超过 30 天：对 retained plan 的 plans（`plans.plans` 顺序）与其 offerings（`offerings.offerings` 顺序，含随后过期者）逐一检查；`now.UTC()` 日期减 `verified_at` 日期严格 `> 30` 天（31 天及以上；恰好 30 天不告警）。消息固定：`price data may be stale: plan <PlanID> verified_at <YYYY-MM-DD>`、`price data may be stale: offering <OfferingID> verified_at <YYYY-MM-DD>`；仅 warning、exit 0。
  - `effective_until` 过期：非 nil 且 `effective_until` 日期严格早于 `now.UTC()` 日期（当天尚未过期）；从 `CatalogFreshness.Offerings` 排除并告警 `offering <OfferingID> expired on <YYYY-MM-DD>; excluded`；仅对 retained plan；`--plan` 子集下其他 plan 的过期 offering 也不进入 effective offerings，但不输出其 warning。
  - `promo == true && effective_until == nil`：对 retained plan 的 offerings 告警 `offering <OfferingID> is promo; expiry not published`；仍保留在 catalog/既有排除语义中，不自动改变 offer 状态或 T12 offering_flag；与 T12 `offering_flag` 的 promo warning 是两条不同消息、都保留、不互相去重替换。
  - 警告顺序固定：stale plans（plans 顺序）→ stale offerings（offerings 顺序）→ expired offerings（offerings 顺序）→ promo-no-expiry offerings（offerings 顺序），均按 retained plan 过滤。
- warnings 合并顺序（T13 更新 T12 既有顺序）：`mergeWarnings(result.Warnings, result.Verdict.Warnings)` → trap messages（effective input 的 `DetectTraps` 经 retained plan 过滤、`appendWarningsUnique`）→ freshness warnings（上列固定顺序）→ CLI quality warnings（默认缺失/空 evidence）→ compare 回落 warning（仅 compare）→ `v01NotAnsweredWarnings()`，全程 `appendWarningsUnique` 去重保首次顺序。人类输出 warnings 区块位置、`Warning: ` 前缀、stdout/stderr、退出码语义不变。共享 fixture 在注入 `2026-12-14T00:00:00Z` 下 `verified_at=2026-12-14`、无 promo/未过期，因此既有 7 份 compare/rank golden 与 `trap_compare.txt`/`trap_rank.txt` 必须保持字节级不变。
- compare `--json` schema（字段声明顺序固定即输出顺序）：
  ```json
  {
    "schema_version": 1,
    "generated_at": "2026-12-14T00:00:00Z",
    "workload": {"version": 1, "time_profile": {"timezone": "Etc/GMT+7", "active_hours": []}, "tasks": [], "quality": {"benchmark": "aa-coding-agent@2.1", "accept_sources": ["independent"]}},
    "verdict": {
      "recommended_subscription": "opencode-go",
      "recommended_subscription_cost_usd": 10.0,
      "cheapest_overall": "opencode-console",
      "cheapest_overall_cost_usd": 9.9452,
      "reason": "cheapest fitting subscription",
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
        "bottleneck": {"window": "30d", "burn_pct": 15.478533, "limit_pct": 100, "ratio": 0.15478533},
        "assignment": [
          {"task": "daily", "model": "deepseek-v4.1-flash", "offering": "opencode-go/deepseek-v4.1-flash", "list_cost_usd": 0.005484, "burn_pct": 0.005484, "effective_cost_usd": 0.0005484}
        ]
      }
    ],
    "warnings": []
  }
  ```
  （示例中 `workload` 仅为结构示意，实际必须完整透传加载的 workload 文档；`reason` 与字符串字段的枚举取值见下。）null/枚举规则：`recommended_subscription` 与其 cost、`cheapest_overall` 与其 cost 各自成对 null；`monthly_fit` 在 PAYG setup 为 null，metered 为 bool；`window_fit` 在 PAYG 或无 peaks 为 null，否则 bool；`bottleneck` 在 domain `Setup.Bottleneck == nil`（PAYG/no_eligible）为 null，否则对象（metered no_peaks 仍为 30d 对象）；`assignment` 始终为数组（无 eligible 时 `[]`，元素按 workload task 顺序），其 `burn_pct` 对 PAYG assignment 为 null、metered 为数值；`setups` 顺序完全沿用 `Result.Setups`；`workload` 为加载的 workload 文档原样序列化（全精度，无额外字段）；不新增 `term` 字段。`verdict.reason` 固定按三元规则：有 recommended_subscription → `"cheapest fitting subscription"`；否则有 cheapest_overall → `"no fitting subscription; cheapest overall fallback"`；否则 `"no feasible setup"`。
- rank `--json` schema（字段声明顺序固定；rank 退出码保持 0/1，不引入 exit 2）：
  ```json
  {
    "schema_version": 1,
    "generated_at": "2026-12-14T00:00:00Z",
    "workload": {"version": 1, "time_profile": {"timezone": "Etc/GMT+7", "active_hours": []}, "tasks": [], "quality": {"benchmark": "aa-coding-agent@2.1", "accept_sources": ["independent"]}},
    "task": "hard",
    "quality_floor": "strong",
    "rows": [
      {
        "model": "deepseek-v4.1-flash",
        "model_name": "DeepSeek V4.1 Flash",
        "plan": "opencode-go",
        "offering": "opencode-go/deepseek-v4.1-flash",
        "list_cost_usd": 0.02118,
        "burn_pct": 0.02118,
        "effective_cost_usd": 0.0002118,
        "quality_band": "standard",
        "quality_score": 36.8,
        "quality_harness": "deepseek-harness",
        "status": "eligible"
      }
    ],
    "sensitivity": [
      {
        "task": "hard",
        "plan": "opencode-go",
        "excluded": [
          {
            "task": "hard",
            "plan": "opencode-go",
            "offering": "opencode-go/minimax-m3",
            "model": "minimax-m3",
            "model_name": "MiniMax-M3",
            "reason": "unrated",
            "list_cost_usd": 0.0456,
            "burn_pct": 0.076,
            "effective_cost_usd": 0.0304,
            "selected_offering": "opencode-go/deepseek-v4.1-flash",
            "cost_ratio": 7.3,
            "cost_basis": "burn"
          }
        ]
      }
    ],
    "warnings": []
  }
  ```
  （示例中 `workload` 仅为结构示意，实际完整透传；`warnings` 为最终合并后的完整 warnings，文本/顺序同人类输出 Warning 行、无前缀。）rank 细节：`rows` 行集合与人类表格完全一致（默认 eligible；`--all` 用 `RankRowsAll`；`--include-free`/`--allow-training` 仅增加对应状态可见行；domain 顺序不重排）；`burn_pct` 对 PAYG row 为 null，否则数值；`quality_band` 取 `RankRow.QualityBand`，空则 `"unrated"`；`quality_score`、`quality_harness` 保留原值（harness 可为空串）；`status`：eligible 映射为 `"eligible"`，excluded 用 domain 字面值 `unrated|promo|train_on_data|unmetered|below_floor`；`sensitivity` 只含当前 task、`Result.Sensitivity` 中 retained plan 的 entries（domain 顺序；`excluded` 空则 `[]`），candidate 的 `burn_pct` 在 `cost_basis == "list_cost"`（PAYG）时为 null 否则数值，`excluded` 顺序沿用 domain；rank JSON 无 `verdict`/`setups`。
- JSON 渲染与流/退出码契约：
  - JSON 用 `encoding/json` Encoder：2 空格缩进、`SetEscapeHTML(false)`、末尾恰一个换行；struct 字段顺序固定；Go map（如 workload peaks）按 encoding/json 键排序；浮点全精度默认编码（不格式化/不舍入）；必填数组空时 `[]`（不输出 null/省略）；可选字段显式 null；无 `term`；无颜色/表格/verdict/explain/`Warning:` 行；数值与人类模式同一计算来源。`workload` 透传按 `catalog.Workload` 既有 JSON tag：`peaks` 带 `omitempty`，nil peaks 时省略该键（固定此行为以保证字节确定）。
  - `--json` 时 stdout 只有 JSON；`--json --explain` 允许但只输出 JSON（ignore explain）；stderr 只有 `Error: ` 错误。退出码：0 成功（含 warnings）；1 flag/配置/数据/校验错误（此时 stdout 为空，不能输出半截 JSON）；compare 无可行 setup（含 PAYG 缺 eligible Console offering）exit 2 且**先完整写出 JSON**（或人类 mode 的表格/verdict/warnings）再返回 exit 2，两个推荐字段及 cost 均 null；rank 无 exit 2。
  - `--json` 不改变 `--plan`/`--all`/可见性 flags/`--allow-unrated`/`--quality`/`--config`/`--catalog` 既有语义；JSON `warnings` 包含 T12 trap messages、freshness、CLI quality/空 evidence、compare 回落、v0.1 不答项（rank 无 compare 回落），不含重复项。
- 校验/错误/退出码边界（核对 SPEC §7，不改已正确实现的行为与文案，除非本票明确）：
  - 已由 T02/T05/T10/T11 实现的：默认本地 quality 缺失（warning 列路径 + DefaultQuality 全 unrated 继续，`--allow-unrated` 可强制）；显式 `--quality` 缺失/不可读/零字节/缺字段/schema/business 非法/benchmark 非 `aa-coding-agent@2.1` → exit 1 stderr；quality 空 evidence warning；`cache_read: null` 按 input price 计并 warning；bounds/null/zero 校验；unrated/mismatch/variant mismatch/harness 警告；`--task` 缺失/未知列 workload 可用 task 名；`--plan` 未知列 `go|go-plus|payg`；compare 无可行 setup exit 2 且仍输出。T13 负责补测这些分支并仅修复发现的缺口，不重写/削弱既有 warning 文案与退出码。
  - 未知引用错误加固：`catalog.Snapshot.Validate` 的 unknown plan/model 错误必须附可用值（按字典序升序、逗号+空格分隔），例如 `offering "%s": unknown plan "%s"; available plans: %s`、`offering "%s": unknown model "%s"; available models: %s`（允许相应更新既有精确匹配测试）；workload `peaks.<window>` unknown task 错误（`internal/catalog/business.go`）附可用 task 名（workload tasks 名字按字典序升序、逗号+空格分隔）；unknown quality_floor 错误实际在 `internal/domain/engine.go` 的 `ComputeWithOptions` 前置校验，须附可用 band IDs（来源为加载后的 `in.Quality.Bands` 的 band ID，按字典序升序、逗号+空格分隔；授权修改该错误文案及相应测试）；以上均 exit 1、stderr `Error: `、stdout 空；quality evidence 的 model key 不做“必须存在于 catalog”额外校验（保持既有 unrated/未使用语义，不扩大范围）。
  - `--catalog DIR` 校验：空字符串等同未提供（embedded）；非空缺失任一四文件/读取失败/权限错误/schema 或 business 校验失败/未知引用 → exit 1、stderr `Error: `、含来源 DIR 与具体文件/原因、stdout 空；多余文件忽略；相对/绝对路径直接交由 `os.DirFS`；compare 与 rank 端到端一致；测试用 `t.TempDir()` 复制/合成四文件，绝不改生产 `catalog/`。
  - 不改 T12 陷阱检测范围/算法/文案/排序（只把有效输入接入比较/输出）；不实现 T14（离线 CI/GoReleaser/发布）；不改 `cmd/quotasim/main.go` 既有 0/1/2 映射；不联网、不新增依赖、不嵌第三方质量分；不改 `internal/catalog` 既有校验规则（除 unknown 错误附可用值）、生产 YAML、共享 `testdata/golden/fixture.yaml`、domain 既有 golden、SPEC/CONTEXT/ADR/docs/AGENTS/tickets；不 `git push`/`git tag`/自行 commit。
- Fixture/测试/golden 边界与红线：
  - 默认禁止修改共享 `testdata/golden/fixture.yaml`、`catalog/` 四 YAML、domain 既有 golden、T10–T12 既有 7 份 compare/rank golden 及 `trap_compare.txt`/`trap_rank.txt`；不得沿用 T12 的 golden 修改授权。固定注入 `2026-12-14T00:00:00Z` 后上述 7 份 compare/rank golden 与 `trap_compare.txt`/`trap_rank.txt` 必须全部字节级不变（只新增 T13 文件）。
  - 显式授权更新测试 helper/断言以消除 golden 时间依赖并适配 T13 新行为：
    * 必须更新 `internal/cli/compare_test.go`、`rank_test.go`、`trap_test.go` 的 `fixtureDeps`/`fixtureRankDeps` 等 deps helper，显式注入固定 `now = 2026-12-14T00:00:00Z`（与 fixture `clock` 相同）及默认 `loadCatalogDir`，禁止继续落到 `time.Now()`；这是既有 human golden 字节稳定的前提，授权修改这些 helper。
    * 为维持两份 trap golden 字节级不变，授权调整 `internal/cli/trap_test.go` 的 `syntheticTrapFixture`：为其 promo offering（如 `opencode-console/promo-offering`）设置非 nil 且相对固定时钟未过期的 `effective_until`（如 `2026-12-31`），使 T13 promo-no-expiry 警告不进入 T12 trap 测试输出；T13 自身的 promo expiry-null 警告用独立的合成 fixture 测试，不得删弱 T12 trap 断言或改 `trap_*.txt`。
    * 显式授权更新因 T13 落地必然失效的既有断言：`internal/cli/trap_test.go` 中 `--json`/`--catalog` 作为 unknown flag 的期望、禁止 stale/expiry/`"schema_version"` 的检查，以及 `internal/cli/rank_test.go` `TestRankWarningsContract` 的 forbidden 列表（移除 stale/expiry，保留 rank 无 compare fallback 断言）；改为断言 T13 新行为（含未触发时仍不伪造 stale/expiry），并相应更新因 unknown 错误附可用值而受影响的 catalog/domain 测试。
  - 新增 `testdata/golden/t13_*.json` 字节级确定性 JSON snapshot golden 与必要的 `testdata/golden/t13_*.txt` 人类输出 golden；测试使用合成 in-memory/temp fixture（含大 workload、stale 31 天、variant mismatch、promo/expiry、PAYG 缺 Console offering）与 `t.TempDir()` + `t.Setenv("XDG_CONFIG_HOME"/"HOME"/"APPDATA")`（不写真实配置），固定 UTC−7 + `domain.ReferenceWeekMonday()` + 注入 `now`；不得嵌入真实第三方质量分数。
  - golden #9：合成超大 workload 使 Go/Go Plus blocked、PAYG feasible → human/JSON 中 `recommended_subscription=null`、`cheapest_overall="opencode-console"`；另用合成 snapshot 移除 Console eligible offerings → 无可行 setup，`recommended_subscription=null`、`cheapest_overall=null`，exit 2 且仍打印完整表格/JSON（两场景各自 golden）。
  - golden #10：注入 now 与合成 `verified_at` 相差 31 天 → `price data may be stale` warning、exit 0；variant mismatch → unrated；JSON snapshot 断言 `fit` 枚举、null 规则、PAYG `monthly_fit`/`window_fit=null`、bottleneck 规则、全精度数字、无 `term`、排序稳定、固定 `generated_at`。
  - 测试覆盖：compare/rank `--json` 排除人类文本/颜色/`Warning:`、stdout 纯 JSON、exit 0/1/2 各路径、`--json --explain`、无可行 setup JSON；rank JSON rows/status/flags/`--all`/`--plan`/sensitivity null 字段；freshness stale/expired/promo-null 边界（30 vs 31 天、effective_until 当天/前一天、plan 过滤、过期 offering 从 compute/DetectTraps/--all/sensitivity 移除、与 T12 offering_flag 两条并存）；`--catalog` 成功/缺文件/非法/未知引用（compare+rank）；未知 plan/model/task 可用值错误；quality 各分支回归；T01–T12 测试全量通过。

**验收项：**
- [x] 新增 `internal/cli/json.go`（显式 snake_case view struct）实现 compare/rank `--json`；compare 顶层 `schema_version/generated_at/workload/verdict/setups/warnings` 与 rank 顶层 `schema_version/generated_at/workload/task/quality_floor/rows/sensitivity/warnings` 字段/顺序/null/枚举/空数组规则完全符合契约；不改 domain 既有类型/计算/排序/推荐/数值
- [x] JSON 输出 2 空格缩进、无 HTML 转义、单尾换行、确定性字段与 map 顺序、全精度浮点、无 `term`/颜色/表格/verdict 文本/额外 `Warning:` 行；`--json --explain` 只输出 JSON；stdout/stderr 分流；失败 exit1 无半截 JSON；compare 无可行 setup exit2 仍先打印完整 JSON/表格且推荐字段与 cost 为 null；rank 保持 0/1
- [x] `now` 注入到 compare/rank deps（默认 time.Now；测试固定 fixture clock）；`generated_at = now().UTC().Format(RFC3339)`；新增 `internal/domain/freshness.go` 的 `CatalogFreshness`/`EvaluateCatalogFreshness`（不修改输入），CLI 在 compute/DetectTraps 前过滤过期 offerings 并对 retained plan 生成本票规定的 stale/expiry/promo-null warnings；过期 offering 不参与 assignment/eligible/RankRows*/Sensitivity/burn/verdict/--all/trap/JSON；T12 检测范围/算法/文案不变
- [x] freshness 边界与文案精确：`verified_at` 严格 >30 天告警（30 天不告警）且仅 warning exit0；`effective_until` 严格早于当前 UTC 日期才过期并排除、当天不排除；`promo && effective_until==nil` 输出 `expiry not published` 警告并与 T12 `offering_flag` 并存；warning 顺序 stale plans→stale offerings→expired→promo-null 且按 retained plan 过滤；合并顺序 domain/verdict→trap→freshness→CLI quality→compare 回落→v0.1 不答项、去重保序；共享 fixture 固定时钟下既有 7 份 golden 与 2 份 trap golden 字节级不变
- [x] warning 合并后 JSON 顶层 `warnings` 与人类 `Warning:` 文本/顺序一致（含 T12 trap/quality/回落/v0.1 不答项，rank 无 compare 回落）；compare `verdict.warnings` 仅 `Result.Verdict.Warnings`；compare `verdict.reason` 按三态固定字符串；PAYG `monthly_fit`/`window_fit`/assignment `burn_pct` 为 null、`fit=yes`/`fit_scope=no_limits`；bottleneck null/对象规则；workload 原样透传
- [x] rank JSON rows 与人类表格行集合/顺序一致（默认/--all/--include-free/--allow-training/--plan），status eligible→`"eligible"` 其余 domain 字面值，`burn_pct` PAYG/null、`quality_band` 空→`"unrated"`、`quality_harness` 原值；sensitivity 当前 task retained entries 与 candidate 字段/顺序/`burn_pct` list_cost→null 正确；无 `verdict`/`setups`
- [x] `--catalog DIR` 在 compare/rank 端到端生效（复用 `LoadSnapshotDir`，四文件齐备与 schema+business 校验、错误含来源路径、空值用嵌入快照、相对/绝对路径、不混合/不联网、与 `--quality`/`--config` 独立）；测试用 `t.TempDir()` 合成 catalog，不改生产 `catalog/`
- [x] 校验/错误契约：默认 quality 缺失/空 evidence、显式 quality 缺失/不可读/零字节/非法/benchmark 不符、`cache_read: null`、bounds/null/zero、unrated/mismatch/harness、compare 无可行 setup exit2 等既有行为有测试覆盖且不回归；`--task`/`--plan` 未知列可用值；catalog unknown plan/model 与 workload unknown task / unknown quality_floor 错误附固定排序可用值、exit1 stderr `Error: `、stdout 空；除 unknown 错误附可用值外不改既有校验规则/文案
- [x] goldens #9/#10 与测试矩阵：合成场景覆盖超大 workload PAYG feasible（recommended null/cheapest opencode-console）、Console 缺 eligible offering（无可行 setup exit2 仍打印表格/JSON）、31 天 stale exit0、variant mismatch unrated、JSON snapshot 固定 fit/null/全精度/无 term/排序；新增 `testdata/golden/t13_*.json`（及必要 `t13_*.txt`）字节级 golden；deps helper 注入固定 now（2026-12-14T00:00:00Z）与 `syntheticTrapFixture` promo 设未过期 `effective_until` 使既有 7 份 golden + trap goldens 字节级不变；更新 T12 失效测试 forbidden 断言并保留未触发不伪造断言；不嵌真实第三方质量分、`t.TempDir()`+`t.Setenv` 重定向、固定 UTC−7/ReferenceWeekMonday/注入 now；T01–T12 全量测试不回归
- [x] 红线：未改 `main.go`、`internal/catalog` 除 unknown 错误附可用值外的校验/生产 YAML、`internal/config`、共享 `fixture.yaml`、`catalog/`、domain 既有 golden、T10–T12 既有 golden/trap golden、SPEC/CONTEXT/ADR/docs/AGENTS/tickets；无新依赖、不联网、不 `git push`/tag/commit；`gofmt -l .` 无输出、`go vet ./...`、`go test -count=1 ./...` 通过

### Verification

```bash
gofmt -l .        # 必须无输出
go vet ./...
go test -count=1 ./...
```

Go 1.27.5 在 `~/.local/bin/go`。收工 Status 按既有格式记录验证输出与独立审查结论。

**Status:** done — 验证：`gofmt -l .` 无输出、`go vet ./...` 通过、`go test -count=1 ./...` 全部包 ok；独立代码审查 `reviewer-hy4-flash`：阻断/应修均为无（3 条非阻断建议记录：`json.go` 的 `copyStringPtr`/`copyFloatPtr` 防御拷贝可简化为直接透传、`warnings==nil→[]` 归一化可抽 `nonNilStrings` helper、`freshness.go` 对非 retained 项也解析日期符合当前票面但可按需短路）。实现：`internal/cli/json.go`（compare/rank 显式 snake_case view struct、2 空格/不转义 HTML/单尾换行、null/空数组规则、三态 `verdict.reason`）、`internal/domain/freshness.go`（`CatalogFreshness`/`EvaluateCatalogFreshness`：严格 >30 天 stale、UTC 日期过期排除、promo 无 expiry 警告、retained plan 过滤）、`internal/cli/helpers.go`/`compare.go`/`rank.go`（`now`/`loadCatalogDir` 注入、`--json`/`--catalog DIR`、effective offerings 进入 Compute/DetectTraps、warnings 合并顺序含 freshness）、`internal/catalog/snapshot.go`/`business.go` 与 `internal/domain/engine.go` unknown plan/model/task/quality_floor 错误附字典序可用值、`internal/cli/json_test.go`/`t13_test.go`、`internal/domain/freshness_test.go`/`qualityfloor_test.go`、`internal/catalog/available_values_test.go`、`testdata/golden/t13_golden9_{huge,no_feasible}_compare.{txt,json}`、`t13_golden10_compare.{txt,json}`、`t13_golden10_rank_all.json`；固定注入 `now=2026-12-14T00:00:00Z` 的 deps helper 与 `syntheticTrapFixture` promo 未过期 `effective_until` 使既有 7 份 compare/rank golden 与 `trap_compare.txt`/`trap_rank.txt` 字节级不变；未改 `main.go`/config/生产 catalog YAML/共享 fixture/domain 既有 golden/上游文档。

【图谱引导】本任务含代码结构判断（跨文件/调用关系/影响面）。先用 execute 调 codebase-memory-mcp：`await tools["codebase-memory-mcp"].search_graph({...})`；工具不在可见目录时先 `tools.search({query:"codebase-memory"})` 发现。
证据档默认 Verify（Scout 仅快速正查；负向/全量/死代码结论必须 check_index_coverage）。
汇报闸门：结构性结论要么走过图谱调用，要么写明 grep/read 已足够的**具体理由**；无理由裸声明视为未过闸。

## 离线 CI、GoReleaser 与 v0.1.0 发布就绪

**What to build:** 补齐离线 GitHub Actions CI、GoReleaser 跨平台发布配置、双语 README 定稿、`--help` 与 README 一致、NOTICE 与发布检查单，使仓库达到可发布 v0.1.0 的状态；本票不实际 tag/push/创建 GitHub release（留给 owner 批准）。

**Blocked by:** JSON 输出、校验错误与退出码加固（已 done，T13 提交 `fdd1e1b`；无剩余代码依赖）

**技术选型、范围边界与交付物契约：**
- 文件白名单与红线：
  - 允许新增/修改：`README.md`（定稿）、`internal/cli/root.go`（仅 `rootLong` 帮助文案）、`internal/cli/root_test.go`（仅帮助/发布资产关键内容断言）、新增 `.github/workflows/ci.yml`、`.goreleaser.yaml`、`NOTICE`、`docs/release-checklist.md`；`.gitignore` 仅复核（现有已含 `/dist/`、`/quotasim`、`*.exe`，无遗漏则不改）；`tickets.md` 仅由编排者收工勾选/写 Status，worker 不改。
  - 禁止修改：`SPEC.md`、`CONTEXT.md`、`docs/adr/`、`AGENTS.md`、`docs/agents/implementation-flow.md`、`LICENSE` 正文（保留占位不动）、`cmd/quotasim/main.go`（不加 version 变量/子命令、不改退出码）、`internal/cli/init.go`/`compare.go`/`rank.go` 的 help 与行为逻辑（子命令 help 已覆盖本地质量要求，不改）、`internal/catalog`/`internal/config`/`internal/domain`、`catalog/`、`schema/`、`go.mod`/`go.sum`（无新依赖）、既有 `testdata/golden/*` 与共享 `testdata/golden/fixture.yaml`；不实现 v0.2；不联网/不嵌真实第三方质量分；不提交 `dist/`/二进制/大 GIF；不 `git push`/`git tag`/`gh release`；不新增 `ATTRIBUTION`（默认仅 `NOTICE`，README 只引用实际存在文件）；不伪造 CI/goreleaser 验证结果。
- 离线 CI（`.github/workflows/ci.yml`）：
  - `name: ci`；触发仅 `push` 与 `pull_request` 的 `main` 分支（`branches: [main]`），不配置 `tags`/`release`/`workflow_dispatch`/`schedule`，不触发发布。
  - 单 job（`offline`，`runs-on: ubuntu-latest`）；`permissions: { contents: read }`；`concurrency` 按 workflow + ref 分组且 `cancel-in-progress: true`；无 secrets、无第三方 action、无 `go get`/网络数据检查；仅用官方 `actions/checkout@v4` 与 `actions/setup-go@v5`（`go-version-file: go.mod`、`cache: true`），Go 固定为 `go.mod` 的 `1.27.5`，禁止 `latest stable`（SPEC §9 该句视为过期文本）。
  - 步骤固定为：`test -z "$(gofmt -l .)"`（`gofmt -l .` 必须无输出）、`go vet ./...`、`go test -count=1 ./...`；schema/embed（`schema/embed_test.go` 等）与 golden（domain/CLI golden tests）已被 `go test ./...` 覆盖，不另设重复步骤；任一命令非零退出即失败；不运行 `goreleaser release`、不 tag/publish、不跑 live drift。
  - 本地无 `actionlint`/`yamllint` 且仓库当前无 GitHub remote：不安装校验器、不联网；本地仅跑等价命令并人工核对 YAML 语法/字段；真实 workflow 运行与 GitHub 语法由 owner 推送到 GitHub 后观察，Status 必须如实记录「CI 未在本地真实运行」，不得声称已通过。
- GoReleaser（`.goreleaser.yaml`）：
  - `version: 2`、`project_name: quotasim`；`builds` 单个 `id: quotasim`、`main: ./cmd/quotasim`、`binary: quotasim`、`env: [CGO_ENABLED=0]`；目标矩阵固定为 `darwin/amd64`、`darwin/arm64`、`linux/amd64`、`linux/arm64`、`windows/amd64`；不注入 ldflags/version/commit/date（`main.go` 无 version 变量，本票不加 version 子命令），无联网 `before`/`after` hooks，无 nfpm/brew/scoop/其他外部发布器。
  - `archives`：linux/darwin 用 `tar.gz`、windows 用 `zip`（`format_overrides`）；`name_template` 含 `ProjectName`/`Version`/`Os`/`Arch`；附带 `README.md`、`LICENSE`、`NOTICE`（不得含任何质量数据）；`checksum` 输出 `checksums.txt`；`snapshot` 使用默认 `{{ incpatch .Version }}-next`；`release: { draft: true }` 且仅在 tag 时生效，`goreleaser release --snapshot --clean` 不得产生外部发布副作用；验证后清除 `dist/`，不提交构建产物/二进制（`.gitignore` 已覆盖，仍复核无未忽略产物进入 git）。
  - **工具可用性默认路径**：当前环境未安装 `goreleaser` 且不联网；默认不安装、不修改系统工具链。若环境中 `goreleaser` 可用，则执行 `goreleaser check` 与 `goreleaser release --snapshot --clean` 并记录真实输出；若不可用，则完成配置并静态/人工核对 YAML，在 Status 记为「goreleaser 本地未验证（owner 待验）」，不阻塞其余交付，不得伪造成通过。若 owner 后续授权安装，必须另行批准固定版本与联网。
- README 定稿（`README.md`，中英双语镜像且内容一致）：
  - 删除全部 `draft`/`under construction`/`Coming soon`/占位注释与占位章节，改为 v0.1 实际可用文档；所有链接只指向实际存在文件（`./LICENSE`、`./NOTICE`），不再引用不存在的 `ATTRIBUTION`。
  - 必含章节（英文/中文各一份，镜像）：① 覆盖与非目标：3 个 plan（OpenCode Go/Go Plus/Console PAYG）、31 个 Go chat 模型（decision/embedding 不覆盖）、单一基准 `aa-coding-agent@2.1`（Artificial Analysis Coding Agent Index v2.1）、本地嵌入 catalog 快照/运行时不联网；v0.1 不答 6 项（Ollama、年付/多期计费、payg overflow、Go Teams、多源质量、catalog-sync/live drift）。② 5 分钟跑出第一张表（开箱路径优先，避免首步 exit 1）：`go build -o quotasim ./cmd/quotasim`、`./quotasim init --preset typical --yes`，然后直接运行无需本地质量文件的路径 `./quotasim compare --allow-unrated` 与 `./quotasim rank --task hard --allow-unrated`（默认 quality 文件缺失时 warning + 全部 unrated）；随后说明默认 workload 路径 `~/.config/quotasim/workload.yaml`（Windows `os.UserConfigDir()`）与 `--config FILE`、默认 quality 路径 `~/.config/quotasim/quality.yaml`（Windows `os.UserConfigDir()/quotasim/quality.yaml`）与 `--quality FILE`；带本地质量文件的命令 `./quotasim compare --quality ~/.config/quotasim/quality.yaml` 与 `./quotasim rank --task hard --quality ~/.config/quotasim/quality.yaml` 必须放在「先将③的合成示例保存到 `~/.config/quotasim/quality.yaml`（或 `--quality FILE` 指向自建文件）」之后，并注明显式 `--quality` 路径缺失/非法会 exit 1；③ 本地质量证据：说明仓库不随附/不分发第三方质量数据（ADR-0018），用户自行提供 `quality.yaml` 并遵守来源条款；提供一段符合 `schema/quality.schema.json` 的**合成** `quality.yaml` 示例（benchmark `aa-coding-agent@2.1`，分数/模型/日期均为合成值，绝不复制真实 AA 分数或第三方数据）；说明默认文件缺失时 warning + 全部 unrated，可用 `--allow-unrated`；显式 `--quality` 缺失/非法 exit 1。④ 时间/峰值假设：月度按代表性 30 天、weekly 按 UTC 周一 00:00 重置、5h 使用最忙 5h 块；不建模首次使用后 5 小时锚点/账单周期起始日/峰值频率；月度任务均匀分布在 active hours 用于价格加权；无 peaks 时 fit 为 unknown（monthly only）且 peak 输出为 count-only/average-priced estimate。⑤ 行为简述：`--json` 稳定 schema、`--catalog DIR` 覆盖、`--explain`、退出码（0 成功/1 配置或数据错误/2 compare 无可行 setup 仍输出；rank 仅 0/1）。⑥ 开发/测试命令 `gofmt -l .`、`go vet ./...`、`go test -count=1 ./...` 与 Go 1.27.5 要求。⑦ 许可证：代码 Apache-2.0（`LICENSE`）与本地质量数据许可分开，见 `NOTICE`。
  - 30 秒 GIF（SPEC §9）：本票默认不强制交付、不阻塞验收；不得伪造 GIF 或写入不存在的链接；不提交未授权的大 GIF/二进制；在发布检查单记 owner 决定项（如后续提供再补链接）。
- `--help` 与 README 一致（`internal/cli/root.go` 仅改 `rootLong`）：
  - `rootLong` 保留现有 v0.1 覆盖与 6 项不答，并补充：仓库不分发第三方质量数据、需要用户本地 `quality.yaml`（默认 `~/.config/quotasim/quality.yaml` 或 `--quality FILE`），缺失时所有模型 unrated 并 warning、可用 `--allow-unrated`；不得把 v0.2 功能写成已支持。`initLong`/`compareLong`/`rankLong` 已满足要求，不改。
  - `internal/cli/root_test.go` 的 `TestRootHelpSmoke` `want` 增加 `quality.yaml`、不分发/不随附表述、`--allow-unrated` 等关键短语；保留既有断言并确保子命令 help 不回归；`go run ./cmd/quotasim --help` 冒烟可见上述内容。
- NOTICE（根目录 `NOTICE`）：
  - 声明代码以 Apache License 2.0 授权（见 `LICENSE`）；本仓库不随附、不嵌入、不再分发任何第三方 benchmark 质量分数（包括 Artificial Analysis Coding Agent Index v2.1）；质量证据由用户本地 `quality.yaml` 提供，用户须自行核对并遵守其来源条款；测试 fixture 仅使用合成/示例值。
  - 第三方 Go 依赖归属：不编造或复制不准确的许可正文；明确依赖见 `go.mod`/`go.sum` 并保留各自许可，若需逐项许可清单留 owner 后续决定（本票不新增依赖）。
  - `LICENSE` 中的版权人占位 `[yyyy] [name of copyright owner]` 不改、不编造；列为 owner 发布前决定项。
- 发布检查单（`docs/release-checklist.md`）：
  - 文档化发布前检查：工作区干净、Go 1.27.5、`gofmt -l .` 无输出、`go vet ./...`、`go test -count=1 ./...`、若工具可用则 `goreleaser check` 与 `goreleaser release --snapshot --clean` 并核对 5 个平台产物与 `checksums.txt`、README/NOTICE/`--help` 核对、版本号/tag `v0.1.0`。
  - 明确列出需 owner 批准的动作：`git tag v0.1.0`、`git push`、`git push --tags`、`gh release create v0.1.0` 并上传 `dist/` 产物与 `checksums.txt`（默认不发 package registry）、发布后验证下载产物/校验和；本票只写检查单，不执行任何 tag/push/release/上传；不写死 token/secret。
  - 记录 owner 决定项：是否安装/授权固定版本 goreleaser（当前未安装，默认不联网）、30 秒 GIF 是否后续提供、GitHub remote/CI 真实运行观察、`LICENSE` 版权人占位、`NOTICE` 是否需逐项第三方依赖许可清单。
- Owner 决定项与默认路径：goreleaser 默认不装/记未验证；GIF 默认非阻塞/不伪造；CI 真实运行仅 owner 推送后观察；tag/push/GitHub release 仅 owner 批准后执行；NOTICE 不逐项列第三方许可正文；`LICENSE` 版权占位不改。worker 按这些默认路径执行，不得越权联网/安装/发布。

**Fixture/测试边界与红线：**
- 禁止修改共享 `testdata/golden/fixture.yaml`、`catalog/` 四 YAML、`schema/`、domain/CLI 既有 golden 与既有测试 fixture；本票不新增 golden、不改既有 CLI/domain 行为；只允许在 `internal/cli/root_test.go` 补帮助关键短语断言，并可加轻量发布资产检查（检查新增文件存在与关键短语/链接，避免脆弱的全文断言）。
- 绝不嵌真实第三方质量分；README 示例仅合成值；测试用临时 `tmp` 目录 + `HOME`/`XDG_CONFIG_HOME` 重定向跑 README smoke（`init --preset typical --yes --dir "$tmp"` → `compare --config "$tmp/workload.yaml" --allow-unrated` → `rank --task hard --config "$tmp/workload.yaml" --allow-unrated`），不写真实用户配置；验证后删除临时目录与 `dist/`。
- 新增 YAML（workflow/goreleaser）仅做人工字段核对与已有 Go/等价本地命令验证，不安装 `actionlint`/`yamllint`/`goreleaser`，不新增依赖；不伪造 CI/goreleaser 输出。
- 若 `goreleaser` 可用：`goreleaser check`、`goreleaser release --snapshot --clean` 后核对 `dist/` 包含 5 平台 archive 与 `checksums.txt`，随后删除 `dist/`；若不可用：Status 明确记录未验证及 owner 待验。

**验收项：**
- [x] 新增 `.github/workflows/ci.yml`：仅 `push`/`pull_request` 的 `main` 分支；单 job `ubuntu-latest`、`permissions contents: read`、concurrency cancel-in-progress、官方 checkout/setup-go 固定 Go 1.27.5（源自 `go.mod`，无 `latest`）、无 secrets/第三方 action；步骤为 `test -z "$(gofmt -l .)"`、`go vet ./...`、`go test -count=1 ./...`；无 live drift/联网数据检查/发布动作；本地等价命令与人工 YAML 核对通过，真实 CI 未本地运行并如实记录
- [x] 新增 `.goreleaser.yaml`：version 2、project/build/binary `quotasim`、main `./cmd/quotasim`、CGO 关闭、固定 5 平台矩阵（darwin/linux amd64+arm64、windows/amd64）、无 ldflags/version 注入、tar.gz/zip archives 含 README/LICENSE/NOTICE、`checksums.txt`、draft release 仅 tag 生效、snapshot 无外部副作用；配置静态核对完成；若 `goreleaser` 可用则 `check`+`release --snapshot --clean` 真实通过并核对产物，否则 Status 记 owner 待验（不伪造）；`dist/`/二进制未进入 git
- [x] `README.md` 中英双语定稿且镜像一致：删除 draft/placeholder；5 分钟 quickstart 命令可执行且开箱路径优先（先 `--allow-unrated` 演示/默认缺失 warning，再说明将合成示例保存为本地 `quality.yaml` 后用 `--quality` 且显式缺失 exit 1）；含本地 `quality.yaml` 默认路径/`--quality` 合成示例；覆盖/非目标（含 6 项不答与 decision/embedding 排除）；时间/峰值假设；质量证据许可（不分发、用户自担来源条款、ADR-0018、fixture 合成）；`--json`/`--catalog`/退出码简述；开发命令与许可链接有效；无 `ATTRIBUTION` 失效引用；GIF 按默认非阻塞处理且无伪造链接
- [x] `--help` 与 README 一致：`internal/cli/root.go` 的 `rootLong` 保留 6 项不答并新增本地 `quality.yaml`/不分发第三方质量数据/`--allow-unrated` 说明；子命令 help 未改且无 v0.2 误称；`root_test.go` 断言更新且通过；`go run ./cmd/quotasim --help` 冒烟符合
- [x] 根目录 `NOTICE` 定稿：Apache-2.0 指向 LICENSE、不随附/不嵌入第三方质量分、用户本地质量证据自行遵守来源条款、fixture 仅合成值、与 README/LICENSE 一致；不编造版权人/许可正文，依赖归属默认按 `go.mod`/`go.sum` 处理；`LICENSE` 正文/占位未改
- [x] `docs/release-checklist.md` 完成：列明 clean tree/Go/gofmt/vet/test/可选 goreleaser snapshot/产物校验/README+NOTICE+help/版本 tag `v0.1.0`；明确 owner 批准动作（tag、push、push tags、`gh release create` 上传 artifacts+checksums、默认不发 package registry、发布后验证）；本票未执行 tag/push/release、无 secrets；记录 goreleaser/GIF/CI remote/版权占位/依赖清单 owner 决定项
- [x] 红线与验证：未改 SPEC/CONTEXT/ADR/AGENTS/implementation-flow、LICENSE 正文、`main.go`、子命令 help/行为、domain/catalog/config/schema/生产 YAML、共享 fixture/既有 golden、`go.mod`/`go.sum`；无新依赖/不联网/无真实第三方质量分/无未授权二进制或 `dist/`；`gofmt -l .` 无输出、`go vet ./...`、`go test -count=1 ./...` 通过；README smoke 在临时 HOME/XDG 下通过；Status 按既有格式记录真实输出、独立审查结论、未验证项与 owner 待批准动作

### Verification

```bash
export PATH="$HOME/.local/bin:$PATH"
gofmt -l .        # 必须无输出
go vet ./...
go test -count=1 ./...
go run ./cmd/quotasim --help

# README smoke（临时 HOME/XDG，避免写真实用户配置）
tmp=$(mktemp -d)
HOME="$tmp/home" XDG_CONFIG_HOME="$tmp/xdg" go run ./cmd/quotasim init --preset typical --yes --dir "$tmp"
HOME="$tmp/home" XDG_CONFIG_HOME="$tmp/xdg" go run ./cmd/quotasim compare --config "$tmp/workload.yaml" --allow-unrated
HOME="$tmp/home" XDG_CONFIG_HOME="$tmp/xdg" go run ./cmd/quotasim rank --task hard --config "$tmp/workload.yaml" --allow-unrated
rm -rf "$tmp"

# 仅当 goreleaser 已安装时执行；否则记录未验证，不联网安装
# goreleaser check
# goreleaser release --snapshot --clean
# 核对 dist/ 产物与 checksums.txt 后 rm -rf dist
```

本地可验证：`gofmt`/`vet`/`test`、`--help`、README smoke、YAML 人工核对；仅 CI/owner 环境可验证：GitHub Actions 真实运行、未安装 `goreleaser` 时的 snapshot、tag/push/GitHub release 发布动作。Go 1.27.5 在 `~/.local/bin/go`。收工 Status 按既有格式记录真实命令输出、独立审查结论、未验证项与 owner 批准动作清单。

**Status:** done — 验证：`gofmt -l .` 无输出、`go vet ./...` 通过、`go test -count=1 ./...` 全部包 ok；`go run ./cmd/quotasim --help` 显示 6 项不答及 `quality.yaml`/`--allow-unrated` 说明；临时 HOME/XDG 下 README smoke `init --preset typical --yes` → `compare --allow-unrated` → `rank --task hard --allow-unrated` 均 exit 0；独立代码审查 `reviewer-hy4-flash`：阻断/应修均为无（2 条非阻断建议记录：`docs/release-checklist.md` owner 决定项可注明 `.goreleaser.yaml` 使用 v2.6 起有效的 `archives.formats`/`format_overrides.formats` 字段、安装需 ≥v2.6 或提供兼容说明；README 合成示例模型名不匹配 catalog，可补一句仅演示格式、不会让 catalog 模型 eligible，首张表走 `--allow-unrated`）。实现：`.github/workflows/ci.yml`（push/PR main、单 job ubuntu-latest、`contents: read`、concurrency cancel-in-progress、官方 checkout@v4/setup-go@v5 `go-version-file: go.mod`+cache、固定 Go 1.27.5、`test -z "$(gofmt -l .)"`/`go vet ./...`/`go test -count=1 ./...`、无 secrets/第三方 action/live drift/发布）、`.goreleaser.yaml`（version 2、project/build/binary `quotasim`、`./cmd/quotasim`、CGO 关闭、darwin/linux amd64+arm64 + windows/amd64、无 ldflags/version 注入、tar.gz/zip archives 含 README/LICENSE/NOTICE、`checksums.txt`、snapshot 版本模板、draft release）、`README.md` 双语定稿（开箱路径优先 quickstart、本地路径/合成 `quality.yaml` 示例、覆盖与非目标、时间/峰值假设、质量证据许可、`--json`/`--catalog`/退出码、有效链接 LICENSE/NOTICE、无 ATTRIBUTION/占位）、`internal/cli/root.go`（仅 rootLong 补质量证据段）、`internal/cli/root_test.go`（帮助关键短语 + release assets smoke）、`NOTICE`、`docs/release-checklist.md`。未验证项/owner 待批准动作：`goreleaser` 初始未安装，后续 owner 授权安装 v2.20.6 并完成 `release --snapshot --clean` 与临时 clone（带 remote）`goreleaser check` 验证（详见 `docs/release-checklist.md`；无 remote 时 check 会因 scm 缺 remote 提前失败）；仓库无 remote，GitHub Actions 真实运行待 owner 推送后观察；30 秒 GIF 未提供（默认非阻塞）；`LICENSE` 版权占位与 NOTICE 依赖许可清单为 owner 决定项；`git tag v0.1.0`、`git push`/`--tags`、`gh release create` 上传 artifacts+checksums 均未执行，需 owner 批准。后续 owner 决定：版权人 `Copyright 2026 quotasim contributors`（已写入 `LICENSE`/`NOTICE`）；按建议新增 `THIRD_PARTY_NOTICES`（汇总实际二进制依赖 jsonschema、cobra、pflag、x/text、yaml.v3、mousetrap 的真实 LICENSE/NOTICE/PATENTS 文本）并打入 GoReleaser 归档；重新验证 `gofmt`/`go vet`/`go test -count=1 ./...` 与 `goreleaser release --snapshot --clean`（5 平台归档含 README/LICENSE/NOTICE/THIRD_PARTY_NOTICES，`sha256sum -c` 全 OK，dist 已清理）。发布：创建 public 仓库 `https://github.com/ryanmi/quotasim` 并推送 `main`，GitHub Actions `ci` 首次运行（50147593515）通过；在 `7baa5fe` 打 `v0.1.0` tag，GoReleaser v2.20.6 生成正式产物并发布 GitHub Release https://github.com/ryanmi/quotasim/releases/tag/v0.1.0（5 平台归档 + `checksums.txt`）；发布后下载全部资产校验 checksums 通过，Linux amd64 归档在隔离 HOME 下 `--help`/`init`/`compare --allow-unrated`/`rank --task hard --allow-unrated` smoke 通过；本地 `dist/` 已清理。

【图谱引导】本任务含代码结构判断（跨文件/调用关系/影响面）。先用 execute 调 codebase-memory-mcp：`await tools["codebase-memory-mcp"].search_graph({...})`；工具不在可见目录时先 `tools.search({query:"codebase-memory"})` 发现。
证据档默认 Verify（Scout 仅快速正查；负向/全量/死代码结论必须 check_index_coverage）。
汇报闸门：结构性结论要么走过图谱调用，要么写明 grep/read 已足够的**具体理由**；无理由裸声明视为未过闸。

