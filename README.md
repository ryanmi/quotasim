# quotasim

**Simulate your AI plan before you pay for it.**

`quotasim` is a local-first CLI that simulates an AI usage workload against AI
subscription plans and pay-as-you-go pricing, then recommends a plan and model
assignment.

> Status: v0.1 scaffold (draft README skeleton). Commands beyond `--help` are
> under construction.

## English

### What v0.1 covers

- Plans: **OpenCode Go**, **OpenCode Go Plus**, **OpenCode Console (PAYG)**
- **31** Go chat models (decision and embedding models are not covered)
- A single quality source: **Artificial Analysis Coding Agent Index v2.1**
- A local, manually reviewed embedded catalog snapshot; **no runtime network access**

### What v0.1 does NOT answer (deferred to v0.2)

- **Ollama** (Ollama Pro/Max, dollar pool, off-peak)
- **Annual / multi-month billing** terms
- **payg overflow** / fallback beyond subscription limits
- **Go Teams** / seats
- **Multi-source quality** evidence (BenchLM, vendor/user evidence)
- **catalog-sync** / live drift updates

### Quickstart (placeholder)

```bash
# Build
go build ./cmd/quotasim

# Show help
go run ./cmd/quotasim --help

# Coming soon in v0.1:
#   quotasim init
#   quotasim compare
#   quotasim rank --task hard
```

### Development

Requires Go 1.27.5.

```bash
gofmt -l .
go vet ./...
go test ./...
```

### License

Code is licensed under the Apache License, Version 2.0. See [LICENSE](./LICENSE).
Third-party data attribution and licensing are tracked separately in `NOTICE` /
`ATTRIBUTION`.

## 中文

### v0.1 覆盖范围

- 套餐：**OpenCode Go**、**OpenCode Go Plus**、**OpenCode Console (PAYG)**
- **31** 个 Go chat 模型（不含 decision / embedding 模型）
- 单一质量来源：**Artificial Analysis Coding Agent Index v2.1**
- 本地人工审阅的内嵌 catalog 快照；**运行时不联网**

### v0.1 明确不答（推迟到 v0.2）

- **Ollama**（Ollama Pro/Max、dollar pool、off-peak）
- **年付** / 多月计费周期
- **payg overflow**（订阅超限后的按量兜底）
- **Go Teams** / 席位
- **多源质量**（BenchLM、vendor/user 证据）
- **catalog-sync** / live drift 更新

### 快速开始（占位）

```bash
# 构建
go build ./cmd/quotasim

# 查看帮助
go run ./cmd/quotasim --help

# v0.1 后续命令占位：
#   quotasim init
#   quotasim compare
#   quotasim rank --task hard
```

### 开发

需要 Go 1.27.5。

```bash
gofmt -l .
go vet ./...
go test ./...
```

### 许可证

代码使用 Apache License 2.0，见 [LICENSE](./LICENSE)。
第三方数据归属与许可见后续的 `NOTICE` / `ATTRIBUTION`。
