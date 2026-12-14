# quotasim

A local-first CLI that simulates an AI usage workload against subscription plans and recommends a plan plus model assignment. Slogan: "Simulate your AI plan before you pay for it."

## Language

### Purchasing

**Plan（套餐）**:
A purchasable subscription with a price, billing term, and quota rules.
_Avoid_: Tier, subscription level

**Billing term（计费周期）**:
A commitment length and its upfront price for a plan.
_Avoid_: Plan

**Horizon（比较周期）**:
The number of months over which setups are compared; a term longer than the horizon is paid in full but only partly used.
_Avoid_: Term, duration

**Pay-as-you-go（按量付费）**:
A plan with no meter; every task is billed at list cost.
_Avoid_: API plan, free tier

**Offering（售卖形态）**:
A model as sold under a specific plan, with its own token prices and allowance. The same model can have several offerings.
_Avoid_: Model, SKU

**Promo offering（促销售卖形态）**:
A free or limited-time offering; it is excluded from the default ranking because its price and availability can change without notice.
_Avoid_: Free model

**Train-on-data offering（训练数据售卖形态）**:
An offering whose provider may use request data for training; it is excluded from the default ranking.
_Avoid_: Contributor

**Model（模型）**:
A model family and version independent of how it is sold.
_Avoid_: Offering

**Setup（方案）**:
A single plan plus an assignment of each task type to an offering sold under that plan.
_Avoid_: Combo, portfolio

**Portfolio（组合）**:
A set of setups across multiple plans.
_Avoid_: Setup

### Workload

**Task type（任务类型）**:
A class of work with its own token profile, monthly count, and quality floor.
_Avoid_: Use case, workload

**Workload（用量画像）**:
The user's set of task types and their monthly counts.
_Avoid_: Usage (usage is observed consumption; workload is planned demand)

**Workload preset（用量预设）**:
A named starter workload (light, typical, heavy) with default task counts and token profiles.
_Avoid_: Template, example

**Peak scenario（峰值场景）**:
Optional counts per task type for the busiest 5-hour block and busiest week, used to check window limits without simulating a calendar.
_Avoid_: Schedule, timeline

**Time profile（时间画像）**:
The user's timezone and active hours, used to estimate what share of usage falls in each price window.
_Avoid_: Calendar, schedule

### Quality

**Quality evidence（质量证据）**:
A benchmark score for an exact model variant together with the benchmark name and version, the harness it was measured in, the source, and the measurement date.
_Avoid_: Score, rating

**Variant（变体）**:
The exact model version or provider edition (preview, contributor, free) that a quality evidence record refers to.
_Avoid_: Model, offering

**Variant match（变体匹配）**:
The explicit mapping between an offering's provider model ID/variant and a quality evidence record: `exact`, `unknown`, or `mismatch`. Unknown or mismatch means unrated.
_Avoid_: Fuzzy name match

**Unmetered offering（无计量售卖形态）**:
A promo/free offering with no allowance; it may be shown but never enters automatic burn ranking.
_Avoid_: Free tier

**Evidence source（证据来源）**:
The provenance of a quality evidence record: independent, benchmark, vendor, third-party, or user.
_Avoid_: Confidence

**Supported evidence（受支持证据）**:
Quality evidence produced by an independent evaluator or the benchmark's own run; it can satisfy a quality floor by default.
_Avoid_: Trusted score, verified score

**Estimated evidence（估计证据）**:
Quality evidence from a vendor, third party, or carried page; it can inform but does not satisfy a quality floor unless explicitly allowed.
_Avoid_: Unsupported, fake

**Harness（评测脚手架）**:
The agent scaffold and settings a benchmark score was measured with, such as OpenCode.
_Avoid_: Agent

**Quality band（质量档）**:
An ordered capability tier defined by score cutoffs for one benchmark version.
_Avoid_: Tier, grade

**Quality floor（质量门槛）**:
The lowest quality band a task type accepts.
_Avoid_: Min score

**Eligible set（候选集）**:
The offerings whose models meet a task type's quality floor.
_Avoid_: Candidate list (that implies a hand-maintained list)

**Unrated（未评级）**:
A model with no quality evidence for the benchmark a task type requires; it is not eligible by default.
_Avoid_: Unknown, unbenchmarked

### Cost and quota

**Price schedule（价格表）**:
The base token prices of an offering plus the UTC windows in which they are multiplied.
_Avoid_: Pricing

**Price window（价格窗口）**:
A UTC time range in which an offering's token prices carry a multiplier.
_Avoid_: Peak (some windows are discounts)

**List cost（标价成本）**:
The USD cost of a task at an offering's time-weighted token prices, before applying the plan's allowance.
_Avoid_: Price, cost

**Meter（计量器）**:
A plan-level monthly budget, expressed as 100%, that burn from every offering draws down.
_Avoid_: Pool, quota

**Allowance（额度分母）**:
The dollar value of list-price usage a plan includes for one offering. It is a denominator, not a prepaid balance.
_Avoid_: Credit, quota, limit

**Burn（烧池）**:
The share of a plan's meter consumed by a task or workload. `burn_fraction = list cost ÷ the offering's allowance`; display uses `burn_pct = 100 × burn_fraction`.
_Avoid_: Cost, usage

**Limit（窗口上限）**:
A cap on burn within a time window, expressed as a percentage of the monthly allowance.
_Avoid_: Allowance, quota

**Window capacity（窗口容量）**:
The maximum number of tasks of a given type that fit within a limit window.
_Avoid_: Threshold

**Fit（够用）**:
A setup fits when every checked limit is within bounds. `fit=yes` means monthly and all provided window limits pass; `fit=no` means a checked limit fails or the plan blocks; `fit=unknown` means monthly passes but no peak scenario was provided. Never claim unconditional fit when windows are unchecked.
_Avoid_: Enough, sufficient, unconditional fit

**Effective cost（满池折算成本）**:
The part of the plan price allocated to a task when the allowance is fully used: `plan price × burn_fraction`. It is a comparable unit cost, not the actual bill.
_Avoid_: Actual cost, real cost

**Actual cost（实际月成本）**:
The monthly out-of-pocket cost of a setup: the plan price plus any charges beyond its limits.
_Avoid_: Effective cost, list cost

**Monthly equivalent（月均成本）**:
A billing term's price divided by its months; a comparison figure, not the monthly cash flow.
_Avoid_: Actual cost, monthly price

**Overage policy（超限策略）**:
The rule for usage beyond a limit: block it or bill it at list price.
_Avoid_: Overflow

**Overflow（超限用量）**:
Usage that exceeds a limit.
_Avoid_: Overage

**Fallback（兜底）**:
The offering or plan whose list prices are charged for overflow when a plan's overage policy is payg.
_Avoid_: Overflow

**Blocked（被卡住）**:
A setup is blocked when its burn exceeds a limit and its overage policy does not allow overflow.
_Avoid_: Over capacity (that is exceeding a limit, even when payg is allowed)
