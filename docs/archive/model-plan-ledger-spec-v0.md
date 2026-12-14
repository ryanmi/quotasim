# 模型/套餐算账工具 — v0.1 项目规格

> 定位：不是用量报表（ccusage 已做得很好），而是**决策模拟器**——
> 回答“按我的用量，选哪个套餐、日常/疑难各用哪个模型最划算”。
> 第一阶段目标：好上手 + 学习开源闭环 + 解决自己的真实痛点。不做变现设计。

## 1. 核心问题（用户故事）

1. 我每月大概跑 N 个日常任务、M 个疑难任务，买 Go $10 够不够？要不要上 Go Plus / Ollama Pro / 年付？
2. 疑难层在 Kimi K3.1 Pro / MiniMax M4 / GLM-5.3 之间选，考虑额度分母后谁的实际每题成本最低？
3. 如果把日常任务从 A 模型切到 B 模型，共享池能多撑几天？
4. 某个模型单价便宜但额度分母小（例：GLM-5.4 与 GLM-5.3 同价、分母低得多），工具要能自动标出这种“陷阱”。

## 2. 非目标（v0.1 明确不做）

- 不解析各家 agent 日志（那是 ccusage 的活；v0.2 再吃它的 JSON 输出）
- 不做 Web UI、不做账号、不做云同步，纯本地 CLI
- 不内置“模型智力排名”作为真理——质量分由用户填或导入，工具只算账并标注来源/日期
- 不自动抓取价格（先手动维护 YAML + 快照日期，过期提醒；抓取是 v0.3 以后的事）

## 3. 核心概念（数据模型）

```yaml
# plans.yaml — 套餐
plans:
  - id: opencode-go
    name: OpenCode Go
    price_usd_month: 10
    quota:
      type: shared_pool_percent   # 所有模型共享一个池，按百分比累加
      windows:                    # 窗口上限（占月池百分比）
        - { span: 5h,  limit_pct: 20 }
        - { span: 7d,  limit_pct: 50 }
        - { span: 30d, limit_pct: 100 }
  - id: ollama-pro
    name: Ollama Pro
    price_usd_month: 20
    quota:
      type: dollar_pool           # 直额美元池，1:1 扣，无窗口
      amount_usd: 60

# models.yaml — 模型（价格与额度分母都带快照日期）
models:
  - id: kimi-k3.1-pro
    plan: opencode-go
    price: { input: 2.00, output: 10.00, cache_read: null }  # USD / 1M tokens
    allowance_usd: 60        # 该模型在 Go 档的额度分母（2026-11-25 上调后；Plus/Teams 不同，见下）
    quality: { tier: hard, score: null, source: "user" }
    snapshot_date: 2026-12-13

# workload.yaml — 我的用量画像
workload:
  tasks:
    - { name: daily,  per_month: 300, input_tokens: 40000, output_tokens: 6000, cache_hit_rate: 0.7 }
    - { name: hard,   per_month: 25,  input_tokens: 120000, output_tokens: 20000, cache_hit_rate: 0.5 }
```

额度机制至少支持三种（这是工具的通用性所在）：
1. `shared_pool_percent`：共享池百分比（OpenCode Go 型）
2. `dollar_pool`：美元直额池（Ollama Pro 型）
3. `pay_as_you_go`：纯按量 API（无池，直接算钱）

## 4. 核心计算

- 单任务美元成本 = input×单价 + output×单价 + cache_read×缓存价（按命中率拆分）
- 共享池烧池率 = 单任务美元成本 ÷ 该模型额度分母 × 100%
  （例：某疑难模型每题烧 3.8% → 月池约够 26 题；便宜量大模型每题 0.56% → 约 178 题）
- 月度模拟：各任务类型 × 次数累加烧池%，对照 5h/7d/30d 窗口上限，输出
  预计耗尽日、窗口是否先卡住、剩余冗余
- 套餐对比：同一 workload 在不同 plan 下的月成本 + 是否够用 + 每题实际成本
- What-if：替换某类任务的模型，输出烧池变化与可多跑题数
- 陷阱检测：同价不同分母、单价低但烧池高、免费模型额度/期限标注

## 5. CLI 命令（v0.1 只做前三条）

```
rightmodel init                 # 生成示例 plans/models/workload 配置
rightmodel compare              # 同一 workload 下对比所有套餐：够不够、多少钱
rightmodel rank --task hard     # 某类任务下模型按实际每题成本排序（标注质量档）
rightmodel simulate             # 当前组合的月度烧池模拟与耗尽预测
rightmodel whatif --task daily --model glm-5.3   # v0.2
rightmodel import ccusage.json  # v0.2：用真实用量校准 workload
```

输出：一张终端表格 + 一句结论（如“Go $10 够用，月池用 78%，瓶颈是 5h 窗口而非月池”）。
支持 `--json` 供脚本使用。

## 6. 技术选型（学习导向）

- 语言：Go（单二进制、跨平台发布简单，符合现有技术栈）
- 配置：YAML；价格数据与代码分离，社区可 PR 更新价格
- 测试：核心计算写表驱动测试 + golden file（用真实选型案例做回归：
  工具应能复现“日常 DeepSeek V4.1 Flash + 疑难 Kimi K3.1 Pro + GLM-5.3 便宜量大”
  的结论，并标出 GLM-5.4 陷阱）
- 发布：GitHub Actions CI + GoReleaser（Win/Mac/Linux 三平台）
- 许可证：Apache-2.0；README 中英双语，30 秒演示 GIF

## 7. 里程碑（每周约 5 小时）

| 周 | 交付 |
|---|---|
| 1 | 仓库 + README 草稿 + 配置格式定版；给 ccusage/opencode-quota 提 1 个小 PR 热身 |
| 2 | 核心计算 + `compare` 命令能跑通自己的真实数据 |
| 3 | `rank` + `simulate` + 表格输出打磨 |
| 4 | CI + GoReleaser 发 v0.1.0；自己每周算账改用它 |
| 5–6 | 发中文社区 + Reddit/HN；回 issue；写一篇算账方法论文章引流 |

## 8. 成功标准（第一阶段，与钱无关）

- 发出 3 个版本；自己每周在用
- 1 个陌生人提 issue 或 PR
- 能复现并解释自己 2026-12 的模型选型结论

## 9. 风险与对策

- 价格/额度变得快 → 数据文件带 snapshot_date，超 30 天输出时警告“数据可能过期”
- 质量分主观 → 工具只呈现“同档内比成本”，跨档比较明确标注质量假设
- 套餐规则各异 → quota.type 抽象先行，新机制加类型不改核心
- 维护疲劳 → 时间盒封顶；价格更新欢迎社区 PR，维护者只审不全包

## 10. 命名

方向：choose the right model。候选 `rightmodel`（仓库名与命令名一致，slogan:
"Choose the right model — and the right plan — for your workload."）。
避开 `modelpick` / `model-picker`：已有同名项目（按 API 单价+基准分选模型），
且与本工具的订阅额度定位不同。定名前查 GitHub 仓库名、Homebrew、npm/PyPI 占用。

## 11. 配置数据设计（细化）

### 11.1 三层分离：catalog（内置，可社区 PR）vs user（个人）

- `catalog/plans.yaml`：套餐定义（价格、quota 类型、窗口规则）
- `catalog/offerings.yaml`：某模型在某套餐下的售卖形态（单价、额度分母）
- `catalog/models.yaml`：模型本体（厂商、上下文、能力标签）
- `~/.config/rightmodel/workload.yaml`：个人用量画像与质量档偏好，不进仓库

关键：**模型 ≠ offering**。同一个 DeepSeek 在 Go 里、走官方 API、在 Ollama 里
是三个 offering，单价和分母都不同；选型比的是 offering，不是模型名。

### 11.2 每条价格数据必须带溯源字段

```yaml
- id: opencode-go/kimi-k3.1-pro
  model: kimi-k3.1-pro
  plan: opencode-go
  price_per_1m: { input: 2.00, output: 10.00, cache_read: null }  # null=未知，禁止用 0 冒充
  allowance_usd: { go: 60, go_plus: 120, go_teams: 65 }           # 分母随套餐档位变
  source_url: https://opencode.ai/v2/docs/console/go/
  verified_at: 2026-12-13
  effective_until: null        # 限时免费/折扣填到期日，过期自动警告
  notes: "2026-11-25 额度由 $15 上调至 $60"
```

规则：未知填 null 不填 0；verified_at 超 30 天输出时警告；限时优惠必须填
effective_until（免费模型到期是这类工具最常见的误导来源）。

### 11.3 计价维度要预留的坑

- 缓存价：cache_read / cache_write 分开，有些厂商只有读价
- 上下文分档价：如 MiniMax M3 有 ≤512K 便宜档 → price_tiers 数组而非单值
- 推理 effort 变体：同一模型 low/high/max 输出量差很多 → workload 侧用
  output_tokens 分布表达，不要写死在模型数据里
- 币种：统一存 USD 原价，展示层换算；不要存换算后的值

### 11.4 首批种子数据（只放自己真在比的，宁缺毋滥）

套餐 3 个：OpenCode Go $10、Go Plus $40、Ollama Pro $20（+ pay_as_you_go 占位）。
模型 7 个，覆盖每个档位与陷阱样本：
DeepSeek V4.1 Flash（日常主力，分母 $100）、GLM-5.3（便宜量大，分母 $200）、
GLM-5.4（陷阱样本：与 5.3 同价 $1.40/$4.40/$0.26，分母仅 $15）、
Kimi K3.1 Pro（疑难主力，$2.00/$10.00，分母 $60）、
MiniMax M4（快而贵，$0.80/$3.10/$0.05，分母 $15）、
Step 5（$1.00/$2.70/$0.10，分母 $60）、Hy4 flash（便宜档，$0.07/$0.281，分母 $100）。
注：以上为 2026-12 上旬快照，入库前逐项对当前 Go 页面复核并填 verified_at。

### 11.5 workload 预设（降低上手门槛）

内置三档画像供新用户直接试：light / typical / heavy（日常+疑难任务数与
token 量级），用户再改成自己的。没有画像就没有模拟，预设决定第一印象。

### 11.6 校验

- JSON Schema 校验 catalog，CI 里跑；社区改价格的 PR 只改 YAML 不碰代码
- 黄金测试：种子数据必须复现已知结论（GLM-5.4 烧池约为 GLM-5.3 的 13 倍等），
  数据改错时 CI 直接红

