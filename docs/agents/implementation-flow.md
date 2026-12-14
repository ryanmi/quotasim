# Implementation flow — quotasim

本项目流程文档。`/orchestrate` Step 0 命中本文件后照此执行；未覆盖处按 orchestrate 的「判断」节。
`SPEC.md`（v0.1 规格）、`CONTEXT.md`（术语）、`docs/adr/` 为上游真源；票面不得与已锁定决策冲突。

## 角色

| 角色 | profile | 职责 |
| --- | --- | --- |
| 编排者 | 当前 session（`orchestrator-deepseek`） | 出票/改票、派单、`--lint`/`--audit`、验收、提交 |
| 票面审查 / 独立代码审查 | `committee-glm`（plan，只读） | 每票派单前审票面；实现后审 diff（Spec + Standards） |
| 实现者 | `worker`（build，auto_accept） | 按票实现；禁止自行改票面范围 |
| 研究 | `research-glm` | 需要外部事实核查时写 cited findings |
| 委员会 / 第二意见 | `committee-deepseek`、`agent_profile_mxjlxwrl_xb2h7fol21`（Gemini 4 Hydrogen，只读顾问） | 阻塞/分歧时升级；非默认派单 |

`advisor-glm`（Advisor · Kimi Pro）本项目**不使用**。

## Tracker

本地 markdown：repo root 的 `tickets.md`（`/to-tickets` 产物），按依赖顺序（blocker 在前）。
每票 `**Blocked by:**` 声明门控；验收项为 `- [ ]` 复选框。编排者负责更新票面状态；全部勾选 = done。
仅 frontier（blockers 全 done）票可派；一次一票。

## 隔离策略

前期串行：一次只派一张票，worker 在当前仓库 `/home/ryan/projects/quotasim` 直接改；验证通过才派下一票。
单写者约束不变；后续若启用 worktree，由 owner 批准后更新本文件。

## 验证命令

```bash
gofmt -l .        # 必须无输出（格式问题需先 gofmt -w）
go vet ./...
go test ./...
```

Go 1.27.5 位于 `~/.local/bin/go`。每张票可另注 `## Verification` 补充命令；编排者验收只认命令的真实输出。
W1 脚手架（go.mod 等）落地前，票面以各自验收项为准。

## 票面审门

每票派单前由 `committee-glm` 审票面（范围、验收、验证命令、与 SPEC/ADR 一致），输出「可派 / 需改」；
编排者合并意见改票，复审 PASS 才派。结构类票面贴 `dispatch-payload.sh --graph-line` 输出；
纯 docs/config-only 票在票面贴一行豁免声明。

## Review 门禁

1. **票面审查**（派单前，`committee-glm`）：通过后才派。
2. **实现**（`worker`，按 `implement` skill）：只做票面范围；派单 prompt 含本文件红线、验证命令与票面验收。
3. **独立代码审查**（实现完成后，`committee-glm`）：两个轴——Spec（是否忠实实现票面/SPEC/ADR）与 Standards（红线与仓库约定）。
   prompt 必带：① 真实 diff（`git diff <base>..<head>`）② Acceptance 逐条判定表 ③ 常见 smell 基线
   （Mysterious Name / Duplicated Code / Feature Envy / Speculative Generality 等）。结论分「阻断 / 应修 / 建议」。
4. **验收**（编排者）：跑验证命令，对照验收清单；不合格退回同一 worker 续做，不换人重开。
5. **提交**：验收通过后编排者 `git commit`（主分支串行提交）。

派单执行按 orchestrate 不变量 2/3：`dispatch-payload.sh --lint`（前置）→ marker 派单 → 完工兜底
（`dispatch-watchdog.sh arm` 或 `wait-children.sh` 闭环）→ 完工通知后 `wait-children.sh --once` → `--audit`。

## 红线

1. 不 `git push`（仓库操作归编排者；push/发布需 owner 明确批准；当前无 remote）
2. 不改 SPEC/ADR 已锁定决策（价格公式、fit 语义、双判定、质量分档等）；发现冲突停下报编排者，新需求进 v0.2 backlog
3. 不运行时联网抓 catalog；v0.1 不实现 `catalog-sync` / live drift；`--catalog DIR` 仅读本地
4. AA 数据嵌入前核对 terms/attribution，补 `NOTICE`/`ATTRIBUTION`（source URL、snapshot date、不暗示 endorsement）；
   代码 Apache-2.0 与第三方数据许可分开；Step 5 Preview 分数不得继承给 `step-5`
5. 不写真实 token/密钥；不提交构建产物/二进制（`.gitignore` 已含）
6. 不自行扩大票面范围；缺信息停下报编排者，不自行补

## 落地清单（每票收工必须全绿）

- [ ] 票面验收项在 `tickets.md` 全部勾选（或注明未决项）
- [ ] 验证命令真实输出已贴回报（通过后编排者记录在票/commit）
- [ ] 独立审查结论无「阻断」项；「应修」已处理或记录
- [ ] 无新增敏感信息/构建产物未跟踪文件
- [ ] 编排者验收通过并 `git commit`

## Abort

出现以下任一情况，停止派单并报 owner：

- `dispatch-payload.sh --lint` 报 marker 或插件断言失败 / `--audit` 与 raw profile 不一致
- worker 两次在同一票上失败同一验收项
- 验证命令不可执行（票面错，不是 worker 错）
- 任何操作会触碰红线（数据许可、SPEC 冲突、范围扩张、push/deploy）

## Deploy 处置

- 本项目为本地 CLI；v0.1 无线上部署，发布由 GoReleaser + tag 负责（W4）
- 回滚：未 push 前直接修复新 commit；已 push 用 `git revert`；发布撤回需 owner 批准
- 任何 push/发布/tag 操作前须 owner 明确同意

## 沉淀纪律

本文件 ≤120 行。新规矩须引用真实事件，单条 ≤2 行；机制能解决的先改机制，不写散文。
