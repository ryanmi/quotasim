# quotasim

**Simulate your AI plan before you pay for it.**

`quotasim` is a local-first CLI that simulates an AI usage workload against AI
subscription plans and pay-as-you-go pricing, then recommends a plan and model
assignment. It runs fully offline against a local embedded catalog snapshot.

## English

### What v0.1 covers

- Plans: **OpenCode Go**, **OpenCode Go Plus**, **OpenCode Console (PAYG)** — 3 plans
- **31** Go chat models (decision and embedding models are not covered)
- A single quality benchmark contract: **Artificial Analysis Coding Agent Index v2.1**
  (`aa-coding-agent@2.1`). The repository distributes no third-party quality
  data; you supply your own local `quality.yaml` (see "Local quality evidence").
- A local, manually reviewed embedded catalog snapshot; **no runtime network access**

### What v0.1 does NOT answer (deferred to v0.2)

- **Ollama** (Ollama Pro/Max, dollar pool, off-peak)
- **Annual / multi-month billing** terms
- **payg overflow** / fallback beyond subscription limits
- **Go Teams** / seats
- **Multi-source quality** evidence (BenchLM, vendor/user evidence)
- **catalog-sync** / live drift updates

### 5-minute quickstart

Out-of-the-box path first — no local quality file needed yet:

```bash
go build -o quotasim ./cmd/quotasim
./quotasim init --preset typical --yes
./quotasim compare --allow-unrated
./quotasim rank --task hard --allow-unrated
```

On Windows the binary is `quotasim.exe` (use `./quotasim.exe ...`).

When the default quality file is missing, `compare` and `rank` print a
warning and treat every model as unrated; `--allow-unrated` includes those
unrated models so you can see a first table immediately.

File locations:

- Workload: default `~/.config/quotasim/workload.yaml`
  (on Windows: `os.UserConfigDir()/quotasim/workload.yaml`), or `--config FILE`.
- Quality: default `~/.config/quotasim/quality.yaml`
  (on Windows: `os.UserConfigDir()/quotasim/quality.yaml`), or `--quality FILE`.

To use your own quality evidence, first save the synthetic example shown in
"Local quality evidence" below to `~/.config/quotasim/quality.yaml`
(or your own file and pass it with `--quality FILE`), then run:

```bash
./quotasim compare --quality ~/.config/quotasim/quality.yaml
./quotasim rank --task hard --quality ~/.config/quotasim/quality.yaml
```

An explicitly given `--quality FILE` that is missing or invalid is an error
(exit 1) — unlike the default path, which only warns.

### Local quality evidence

This repository does not ship, embed, or redistribute any third-party
benchmark quality scores (ADR-0018). Quality evidence comes from a local
`quality.yaml` file that you provide and whose source terms you are
responsible for following. The format follows `schema/quality.schema.json`
with benchmark `aa-coding-agent@2.1` (Artificial Analysis Coding Agent
Index v2.1).

Synthetic example — every model name, score, and date below is invented
for format illustration only; do not treat any value as a real benchmark
score:

```yaml
benchmark:
  id: aa-coding-agent
  version: "2.1"
  source_url: https://example.com/synthetic-quality-source
  measured_at: 2026-01-01

bands:
  - { id: frontier, min: 55 }
  - { id: strong, min: 45 }
  - { id: standard, min: 30 }
  - { id: basic, min: 0 }

evidence:
  example-model-alpha:
    - variant: Example Model Alpha (synthetic)
      benchmark_model_id: example-model-alpha
      harness: opencode
      score: 42.0
      source: independent
      source_url: https://example.com/synthetic-quality-source
      measured_at: 2026-01-01
      match: exact
      selected: true
  example-model-beta:
    - variant: Example Model Beta (synthetic)
      benchmark_model_id: example-model-beta
      harness: opencode
      score: 27.5
      source: independent
      source_url: https://example.com/synthetic-quality-source
      measured_at: 2026-01-01
      match: exact
      selected: true
```

This synthetic example uses invented model IDs that are not in the embedded
catalog. It illustrates the file format only and will not make catalog models
eligible, so `compare --quality` with it reports no feasible models (exit 2).
For a first table without a local quality file, use the `--allow-unrated`
quickstart path above. For real local evidence, replace the example entries
with evidence keyed to the catalog model IDs and variants you want to use.

Behavior summary: if the default quality file is missing, quotasim warns and
treats all models as unrated (use `--allow-unrated` to include them). An
explicit `--quality FILE` that is missing or invalid exits with code 1.

### Time and peak assumptions

- Monthly estimates use a representative 30-day month; the weekly window
  resets Monday 00:00 UTC; the 5-hour window uses the busiest 5-hour block.
- There is no first-use anchor (no "first 5 hours after signup"), no
  billing-cycle start date, and no peak-frequency model.
- Monthly tasks are assumed to spread evenly across your active hours when
  weighting token prices across price windows.
- Without `peaks` in your workload, fit is `unknown` (monthly only).
  Peak output is a count-only, average-priced estimate.

### Behavior notes

- `--json` prints stable, versioned JSON for `compare` and `rank`.
- `--catalog DIR` loads a local catalog directory instead of the embedded
  snapshot (local files only; nothing is fetched).
- `--explain` on `compare` explains the assignment and verdict.
- Exit codes: `0` success; `1` configuration or data error; `2` (compare
  only) no feasible setup — the full table and warnings are still printed.
  `rank` uses only `0`/`1`.

### Development

Requires Go 1.27.5 (`go.mod` pins the version).

```bash
gofmt -l .
go vet ./...
go test -count=1 ./...
```

### License

Code is licensed under the Apache License, Version 2.0. See [LICENSE](./LICENSE).
Your local quality data is licensed separately by its own source; see
[NOTICE](./NOTICE). Third-party Go dependency licenses and notices are in
[THIRD_PARTY_NOTICES](./THIRD_PARTY_NOTICES).

## 中文

### v0.1 覆盖范围

- 套餐：**OpenCode Go**、**OpenCode Go Plus**、**OpenCode Console (PAYG)**，共 3 个
- **31** 个 Go chat 模型（不含 decision / embedding 模型）
- 单一基准契约：**Artificial Analysis Coding Agent Index v2.1**
  （`aa-coding-agent@2.1`）。本仓库不分发任何第三方质量数据；质量证据由你本地的
  `quality.yaml` 提供（见「本地质量证据」）。
- 本地人工审阅的内嵌 catalog 快照；**运行时不联网**

### v0.1 明确不答（推迟到 v0.2）

- **Ollama**（Ollama Pro/Max、dollar pool、off-peak）
- **年付** / 多月计费周期
- **payg overflow**（订阅超限后的按量兜底）
- **Go Teams** / 席位
- **多源质量**（BenchLM、vendor/user 证据）
- **catalog-sync** / live drift 更新

### 5 分钟快速开始

先走开箱路径——此时还不需要本地质量文件：

```bash
go build -o quotasim ./cmd/quotasim
./quotasim init --preset typical --yes
./quotasim compare --allow-unrated
./quotasim rank --task hard --allow-unrated
```

Windows 下可执行文件名为 `quotasim.exe`（用 `./quotasim.exe ...`）。

默认质量文件缺失时，`compare` 与 `rank` 会打印 warning 并把所有模型视为
unrated；`--allow-unrated` 会把这些 unrated 模型纳入，从而立刻看到第一张表。

文件位置：

- workload：默认 `~/.config/quotasim/workload.yaml`
  （Windows：`os.UserConfigDir()/quotasim/workload.yaml`），或用 `--config FILE`。
- quality：默认 `~/.config/quotasim/quality.yaml`
  （Windows：`os.UserConfigDir()/quotasim/quality.yaml`），或用 `--quality FILE`。

要使用你自己的质量证据，请先把下方「本地质量证据」中的合成示例保存为本地
`quality.yaml`（即 `~/.config/quotasim/quality.yaml`，或保存为自建文件并用
`--quality FILE` 指向它），然后运行：

```bash
./quotasim compare --quality ~/.config/quotasim/quality.yaml
./quotasim rank --task hard --quality ~/.config/quotasim/quality.yaml
```

显式给出的 `--quality FILE` 若缺失或非法是错误（exit 1）——与默认路径不同，
默认路径缺失时只会 warning。

### 本地质量证据

本仓库不随附、不嵌入、不再分发任何第三方 benchmark 质量分数（ADR-0018）。
质量证据来自你自行提供的本地 `quality.yaml` 文件，其来源条款由你负责遵守。
格式遵循 `schema/quality.schema.json`，benchmark 为 `aa-coding-agent@2.1`
（Artificial Analysis Coding Agent Index v2.1）。

合成示例——以下模型名、分数与日期全部是编造的，仅用于说明格式，不得当作
真实 benchmark 分数：

```yaml
benchmark:
  id: aa-coding-agent
  version: "2.1"
  source_url: https://example.com/synthetic-quality-source
  measured_at: 2026-01-01

bands:
  - { id: frontier, min: 55 }
  - { id: strong, min: 45 }
  - { id: standard, min: 30 }
  - { id: basic, min: 0 }

evidence:
  example-model-alpha:
    - variant: Example Model Alpha (synthetic)
      benchmark_model_id: example-model-alpha
      harness: opencode
      score: 42.0
      source: independent
      source_url: https://example.com/synthetic-quality-source
      measured_at: 2026-01-01
      match: exact
      selected: true
  example-model-beta:
    - variant: Example Model Beta (synthetic)
      benchmark_model_id: example-model-beta
      harness: opencode
      score: 27.5
      source: independent
      source_url: https://example.com/synthetic-quality-source
      measured_at: 2026-01-01
      match: exact
      selected: true
```

行为小结：默认质量文件缺失时，quotasim 会 warning 并把所有模型视为 unrated
（可用 `--allow-unrated` 纳入）；显式 `--quality FILE` 缺失或非法时 exit 1。

上述合成示例使用了不在内嵌 catalog 中的虚构模型 ID，仅用于说明文件格式，
不会让任何 catalog 模型变为 eligible，因此直接拿它运行 `compare --quality`
会得到无可行模型（exit 2）。没有本地质量文件时，请先走上面的
`--allow-unrated` 快速开始路径；使用真实本地质量证据时，请把示例条目替换为
针对 catalog 模型 ID 与 variant 的证据。

### 时间与峰值假设

- 月度按代表性 30 天估算；weekly 窗口按 UTC 周一 00:00 重置；5h 窗口使用最忙的 5 小时块。
- 不建模首次使用锚点（没有「注册后最初 5 小时」）、不建模账单周期起始日、不建模峰值频率。
- 月度任务均匀分布在 active hours 上，用于价格窗口加权。
- workload 未提供 `peaks` 时，fit 为 unknown（仅月度）；peak 输出为
  count-only、average-priced estimate（仅计数、按平均价估算）。

### 行为简述

- `--json`：为 `compare` 与 `rank` 输出稳定的版本化 JSON。
- `--catalog DIR`：用本地目录 catalog 覆盖内嵌快照（仅读本地文件，不联网抓取）。
- `--explain`：在 `compare` 上解释分配与 verdict。
- 退出码：`0` 成功；`1` 配置或数据错误；`2`（仅 compare）无可行 setup——
  仍输出完整表格与 warnings。`rank` 只使用 `0`/`1`。

### 开发

需要 Go 1.27.5（`go.mod` 固定版本）。

```bash
gofmt -l .
go vet ./...
go test -count=1 ./...
```

### 许可证

代码使用 Apache License 2.0，见 [LICENSE](./LICENSE)。
你本地质量数据的许可由其来源单独决定，见 [NOTICE](./NOTICE)。
第三方 Go 依赖的许可与声明见 [THIRD_PARTY_NOTICES](./THIRD_PARTY_NOTICES)。
