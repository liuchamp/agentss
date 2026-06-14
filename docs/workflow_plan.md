# agentssv1 Workflow 支持规划方案 (v2)

> **基线**: 项目已完成核心重构 — 统一 Agent 接口、Pregel Graph 为默认引擎、
> ADK 适配器、Callback 可观测、全面测试覆盖。
> **下一步**: 引入 Workflow 编排能力，从单 Agent 演进到多步骤/多 Agent 协作。

---

## 1. 当前项目架构回顾

### 1.1 已完成的基础架构

```
cmd/agent/main.go  →  Agent interface (统一入口)
                          │
              ┌───────────┼───────────┐
              ▼           ▼           ▼
         ReActAgent  GraphAgent  ADKRunnerAdapter
         (legacy)    (默认)      (生产推荐)
```

| 组件 | 状态 | 说明 |
|------|------|------|
| `Agent` 接口 | ✅ | `Run(ctx, sessionID, input) (string, error)` + `Stream(...)` |
| 三种 Agent 实现 | ✅ | AGENT_TYPE=react/graph/adk 切换 |
| ToolRegistry | ✅ | 注册/查找/排序, `tool.InvokableTool` 接口 |
| InMemoryStore | ✅ | 线程安全, `[]*schema.Message` 存储 |
| Callback 日志 | ✅ | OnStart/OnEnd/OnError + sessionID |
| HTTP API (REST+SSE) | ✅ | POST /api/v1/chat 和 /chat/stream |
| CI/CD | ✅ | GitHub Actions + Docker + Taskfile |
| 测试覆盖 | ✅ | 7 个测试文件, ~50 个测试函数 |

### 1.2 缺失的能力

| 能力 | 当前 | 目标 |
|------|------|------|
| 确定性多步流程 | ❌ 单 Agent 只能 ReAct 循环 | 可编排的 Workflow DAG |
| 多 Agent 协作 | ❌ 单 Agent 独立运行 | Sequential/Parallel/Loop |
| 字段级数据映射 | ❌ 节点间需类型对齐 | `compose.WithFieldNameMapping` |
| 控制流/数据流分离 | ❌ 绑定在一起 | 可独立传递 |
| 中断与恢复 | ❌ 无状态持久化 | Checkpoint Store |
| RAG 流水线 | ❌ 无文档检索 | Retriever + ChatModel |

---

## 2. Eino Workflow 能力总览

Eino 提供**两条 Workflow 路线**：

```
                    ┌──────────────────────────────┐
                    │     Eino Workflow 能力体系     │
                    ├──────────────┬───────────────┤
                    │ compose.Workflow │ ADK Agent 协作 │
                    │   低级编排 API    │  高级多 Agent   │
                    └──────────────┴───────────────┘
```

### 2.1 compose.Workflow — 确定性 DAG

| 特性 | 说明 |
|------|------|
| 图结构 | **有向无环图 (DAG)**, 不支持环 |
| 节点触发 | `AllPredecessor` — 所有前驱完成才触发 |
| 数据映射 | **字段级别映射**: 输入可来自任意前驱的任意输出字段 |
| 控制/数据分离 | 控制流(执行顺序)和数据流(字段传递)可分开传递 |
| 类型安全 | 节点保持自身业务类型，通过映射组合 |
| 子图嵌套 | 可嵌入其他 Graph/Chain/Workflow 作为子节点 |
| API 风格 | `compose.NewWorkflow[In, Out]()` |

### 2.2 ADK Agent 协作 — 多 Agent 编排

| 类型 | 构造函数 | 行为 |
|------|----------|------|
| **Sequential** | `adk.NewSequentialAgent` | 按数组顺序依次执行子 Agent |
| **Parallel** | `adk.NewParallelAgent` | 并发执行所有子 Agent，全部完成后结束 |
| **Loop** | `adk.NewLoopAgent` | 循环执行子 Agent 序列，直到 BreakLoop 或超 MaxIterations |
| 上下文传递 | `adk.AddSessionValue` / `adk.GetSessionValue` | 跨 Agent 的全局 KV 存储 |

### 2.3 路线选择决策树

```
需要 Workflow?
│
├─ 流程固定、无环、节点是纯业务函数 ──→ compose.Workflow
│   (数据流水线、RAG、ETL 处理)
│
├─ 多 Agent 各自有 ReAct 循环 ──→ ADK Agent 协作
│   (多角色协作、并行搜索、审核流程)
│
├─ 既有 Agent 又有业务函数 ──→ ADK + Workflow 混合
│   (Agent 作为 Workflow 的节点)
│
└─ 有环的复杂流程 ──→ 继续用已有的 Graph (已有实现)
    (ReAct 循环、自洽 Agent)
```

---

## 3. 新增目录结构

```
agentssv1/
├── internal/
│   ├── workflow/                         # 【新增】Workflow 编排
│   │   ├── workflow.go                   #   Workflow 注册中心 & 工厂
│   │   ├── workflow_test.go              #   注册中心测试
│   │   ├── types.go                      #   共享类型定义
│   │   ├── report_workflow.go            #   场景1: 智能报告生成 (compose.Workflow)
│   │   ├── report_workflow_test.go
│   │   ├── rag_workflow.go               #   场景2: RAG 流水线 (compose.Workflow)
│   │   ├── rag_workflow_test.go
│   │   ├── writing_workflow.go           #   场景3: 多 Agent 协作写作 (ADK Sequential)
│   │   ├── writing_workflow_test.go
│   │   ├── research_workflow.go          #   场景4: 并行信息收集 (ADK Parallel)
│   │   └── research_workflow_test.go
│   ├── agent/                            # 【已有】保持不动
│   └── ...
├── cmd/
│   ├── agent/main.go                     # 【修改】注册 Workflow 路由
│   └── workflow/                         # 【新增】Workflow CLI 示例
│       └── main.go
└── docs/
    └── workflow_plan.md                  # 本规划文档
```

---

## 4. 实战场景详细设计

### 场景 1: 智能报告生成 (compose.Workflow)

**流程**: 用户请求 → 搜索信息 → 分析数据 → 生成报告 → 格式化输出

```
┌─────────┐   ┌─────────┐   ┌─────────┐   ┌─────────┐
│ 搜索    │ → │ 分析    │ → │ 报告    │ → │ 格式化  │
│ Node    │   │ Node    │   │ Node    │   │ Node    │
└─────────┘   └─────────┘   └─────────┘   └─────────┘
```

```go
// internal/workflow/report_workflow.go

// 每个节点保持自己的业务类型
type ReportInput struct {
    Topic string `json:"topic"`
}

type SearchOutput struct {
    Results []string `json:"results"`
}

type AnalysisOutput struct {
    Summary  string   `json:"summary"`
    Insights []string `json:"insights"`
}

type ReportOutput struct {
    Report string `json:"report"`
}

func NewReportWorkflow(ctx context.Context, cm model.ChatModel, searchTool tool.InvokableTool) (
    compose.Runnable[*ReportInput, *ReportOutput], error,
) {
    wf := compose.NewWorkflow[*ReportInput, *ReportOutput]()

    // Node 1: 搜索节点 — 输入 ReportInput, 输出 SearchOutput
    searchNode := compose.InvokableLambda(
        func(ctx context.Context, input *ReportInput) (*SearchOutput, error) {
            raw, _ := searchTool.InvokableRun(ctx, `{"query":"`+input.Topic+`"}`)
            return &SearchOutput{Results: []string{raw}}, nil
        },
    )

    // Node 2: 分析节点 — 输入 SearchOutput, 输出 AnalysisOutput
    analysisNode := compose.InvokableLambda(
        func(ctx context.Context, input *SearchOutput) (*AnalysisOutput, error) {
            resp, _ := cm.Generate(ctx, []*schema.Message{
                schema.SystemMessage("分析以下数据并给出洞察。"),
                schema.UserMessage(strings.Join(input.Results, "\n")),
            })
            return &AnalysisOutput{Summary: resp.Content}, nil
        },
    )

    // Node 3: 报告生成节点 — 输入 AnalysisOutput, 输出 ReportOutput
    reportNode := compose.InvokableLambda(
        func(ctx context.Context, input *AnalysisOutput) (*ReportOutput, error) {
            resp, _ := cm.Generate(ctx, []*schema.Message{
                schema.SystemMessage("根据分析生成专业报告。"),
                schema.UserMessage(fmt.Sprintf("摘要：%s", input.Summary)),
            })
            return &ReportOutput{Report: resp.Content}, nil
        },
    )

    wf.AddLambdaNode("search", searchNode)
    wf.AddLambdaNode("analysis", analysisNode)
    wf.AddLambdaNode("report", reportNode)

    wf.AddEdge(compose.START, "search")
    // 字段映射: SearchOutput.Results → analysisNode 的输入
    wf.AddEdge("search", "analysis",
        compose.WithFieldNameMapping(map[string]string{"Results": "Results"}))
    wf.AddEdge("analysis", "report")
    wf.AddEdge("report", compose.END)

    return wf.Compile(ctx)
}
```

---

### 场景 2: RAG 检索增强生成 (compose.Workflow)

**流程**: 查询重写 → 文档检索 → 上下文组装 → 答案生成

```
┌──────────┐   ┌──────────┐   ┌──────────┐   ┌──────────┐
│ 查询重写 │ → │ 文档检索 │ → │ 上下文   │ → │ 答案生成 │
│ (LLM)   │   │(Retriever)│   │ 组装    │   │(ChatModel)│
└──────────┘   └──────────┘   └──────────┘   └──────────┘
```

```go
// internal/workflow/rag_workflow.go

type RAGInput struct {
    Question string `json:"question"`
}

type RewriteOutput struct {
    Query string `json:"query"`
}

type RetrieveOutput struct {
    Documents []*schema.Document `json:"documents"`
}

type RAGOutput struct {
    Answer string `json:"answer"`
}

func NewRAGWorkflow(ctx context.Context, cm model.ChatModel, retriever compose.Runnable[string, []*schema.Document]) (
    compose.Runnable[*RAGInput, *RAGOutput], error,
) {
    wf := compose.NewWorkflow[*RAGInput, *RAGOutput]()

    // 1. 查询重写
    rewriteNode := compose.InvokableLambda(
        func(ctx context.Context, input *RAGInput) (*RewriteOutput, error) {
            resp, _ := cm.Generate(ctx, []*schema.Message{
                schema.SystemMessage("将问题改写为搜索查询："),
                schema.UserMessage(input.Question),
            })
            return &RewriteOutput{Query: resp.Content}, nil
        },
    )

    // 2. 文档检索 (嵌入外部 Retriever)
    retrieveNode := compose.InvokableLambda(
        func(ctx context.Context, input *RewriteOutput) (*RetrieveOutput, error) {
            docs, _ := retriever.Invoke(ctx, input.Query)
            return &RetrieveOutput{Documents: docs}, nil
        },
    )

    // 3. 答案生成
    answerNode := compose.InvokableLambda(
        func(ctx context.Context, input struct {
            Question string
            Docs     RetrieveOutput
        }) (*RAGOutput, error) {
            ctxBuilder := &strings.Builder{}
            for _, d := range input.Docs.Documents {
                ctxBuilder.WriteString(d.Content + "\n")
            }
            resp, _ := cm.Generate(ctx, []*schema.Message{
                schema.SystemMessage(fmt.Sprintf("基于上下文回答：\n%s", ctxBuilder.String())),
                schema.UserMessage(input.Question),
            })
            return &RAGOutput{Answer: resp.Content}, nil
        },
    )

    wf.AddLambdaNode("rewrite", rewriteNode)
    wf.AddEdge(compose.START, "rewrite")

    wf.AddLambdaNode("retrieve", retrieveNode)
    wf.AddEdge("rewrite", "retrieve")

    wf.AddLambdaNode("answer", answerNode)
    // 数据流: START 的 Question 和 retrieve 的 Documents 都传给 answer
    wf.AddEdge(compose.START, "answer",
        compose.WithFieldNameMapping(map[string]string{"Question": "Question"}))
    wf.AddEdge("retrieve", "answer",
        compose.WithFieldNameMapping(map[string]string{"Documents": "Docs.Documents"}))
    wf.AddEdge("answer", compose.END)

    return wf.Compile(ctx)
}
```

---

### 场景 3: 多 Agent 协作写作 (ADK SequentialAgent)

**流程**: 研究员 Agent → 写作者 Agent → 编辑 Agent

```
┌─────────┐   ┌─────────┐   ┌─────────┐
│ 研究员  │ → │ 写作者  │ → │ 编辑器  │
│ Agent   │   │ Agent   │   │ Agent   │
└─────────┘   └─────────┘   └─────────┘
```

```go
// internal/workflow/writing_workflow.go

func NewWritingWorkflow(
    ctx context.Context,
    cm model.ToolCallingChatModel,
    tools []tool.BaseTool,
) (adk.Agent, error) {

    researcher, _ := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
        Model:         cm,
        Instruction:   `你是研究助手。搜索主题信息，输出到 SessionValues["research"]`,
        ToolsConfig:   adk.ToolsConfig{ToolsNodeConfig: compose.ToolsNodeConfig{Tools: tools}},
        MaxIterations: 10,
    })

    writer, _ := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
        Model:       cm,
        Instruction: `你是专业写作者。从 SessionValues["research"] 获取资料，撰写文章。`,
        MaxIterations: 10,
    })

    editor, _ := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
        Model:       cm,
        Instruction: `你是编辑。检查文章质量，修正语法和逻辑。`,
        MaxIterations: 5,
    })

    return adk.NewSequentialAgent([]adk.Agent{researcher, writer, editor}), nil
}

// 使用方式
func runWritingWorkflow(ctx context.Context) {
    sequentialAgent, _ := NewWritingWorkflow(ctx, chatModel, tools)
    runner := adk.NewRunner(ctx, adk.RunnerConfig{
        Agent:           sequentialAgent,
        EnableStreaming: true,
    })
    iter := runner.Query(ctx, "写一篇关于 Go 语言并发模型的文章")
    for {
        event, ok := iter.Next()
        if !ok { break }
        // 处理 event.Output
    }
}
```

---

### 场景 4: 并行信息收集 (ADK ParallelAgent)

**流程**: 用户问题 → 并行搜索(新闻+百科+学术) → 综合汇总

```
            ┌─────────────┐
            │   用户问题    │
            └──────┬──────┘
                   │
           ┌───────┼───────┐
           ▼       ▼       ▼
     ┌────────┐┌────────┐┌────────┐
     │ 新闻   ││ 百科   ││ 学术   │
     │ 搜索   ││ 搜索   ││ 搜索   │
     └───┬────┘└───┬────┘└───┬────┘
         │         │         │
         └─────────┼─────────┘
                   ▼
           ┌──────────────┐
           │  综合汇总    │
           │  Agent      │
           └──────────────┘
```

```go
// internal/workflow/research_workflow.go

func NewResearchWorkflow(
    ctx context.Context,
    cm model.ToolCallingChatModel,
    tools []tool.BaseTool,
) (adk.Agent, error) {

    newsAgent, _ := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
        Model:         cm,
        Instruction:   `搜索最新新闻信息。保存结果到 SessionValues["news"]`,
        ToolsConfig:   adk.ToolsConfig{ToolsNodeConfig: compose.ToolsNodeConfig{Tools: tools}},
        MaxIterations: 5,
    })

    wikiAgent, _ := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
        Model:         cm,
        Instruction:   `搜索百科知识。保存结果到 SessionValues["wiki"]`,
        MaxIterations: 5,
    })

    // 并行执行
    parallelAgent := adk.NewParallelAgent([]adk.Agent{newsAgent, wikiAgent})

    // 汇总
    summaryAgent, _ := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
        Model:       cm,
        Instruction: `结合 SessionValues 中所有信息给出完整回答。`,
        MaxIterations: 5,
    })

    // 先并行后汇总
    return adk.NewSequentialAgent([]adk.Agent{parallelAgent, summaryAgent}), nil
}
```

---

### 场景 5: 循环优化 (ADK LoopAgent)

**流程**: 写作者 → 评审者 → (循环直到满意) → 输出

```go
func NewRefineWorkflow(ctx context.Context, cm model.ToolCallingChatModel) (adk.Agent, error) {
    writer, _ := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
        Model:       cm,
        Instruction: `你负责撰写或修改文章内容。`,
        MaxIterations: 10,
    })

    reviewer, _ := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
        Model:       cm,
        Instruction: `你负责评审文章质量。如果质量合格，输出 [ACCEPT]；否则给出修改建议。`,
        MaxIterations: 5,
    })

    // 循环: writer → reviewer → (若通过则结束，否则继续)
    return adk.NewLoopAgent([]adk.Agent{writer, reviewer}, 5), nil
    // LoopAgent 在第5轮后自动结束
}
```

---

## 5. HTTP API 设计

### 5.1 新增端点

```go
// cmd/agent/main.go 新增路由

// Workflow 相关路由 (可 AGENT_TYPE=workflow 启用)
api := r.Group("/api/v1/workflow")
{
    api.POST("/report", handleReportWorkflow)       // 场景1: 报告生成
    api.POST("/rag", handleRAGWorkflow)             // 场景2: RAG
    api.POST("/writing", handleWritingWorkflow)     // 场景3: 协作写作
    api.POST("/research", handleResearchWorkflow)   // 场景4: 并行研究
}
```

### 5.2 统一的 Workflow 入口 (可选)

```go
// 更简洁的设计：一个统一的 Workflow 端点 + type 字段
r.POST("/api/v1/workflow", handleWorkflow)

func handleWorkflow(c *gin.Context) {
    var req struct {
        Type    string          `json:"type" binding:"required"` // report|rag|writing|research
        Input   json.RawMessage `json:"input" binding:"required"`
    }
    // 根据 req.Type 路由到对应的 Workflow
}
```

---

## 6. 与现有架构的集成

### 6.1 复用现有组件

```
现有组件                         Workflow 中的角色
─────────────                   ──────────────────
internal/llm/eino_client.go  →  ChatModel 工厂, 创建所有 LLM 节点
internal/tool/registry.go    →  提供 Tool 给 Agent/Workflow 节点
internal/memory/store.go     →  Workflow Checkpoint 的状态存储后端
internal/callbacks/handler.go→  Workflow 级别的 Callback 日志
internal/agent/Agent 接口    →  Agent 可作为 Workflow 子节点 (ADK 路线)
internal/agent/graph.go      →  Graph 可作为 Workflow 子图 (compose 路线)
```

### 6.2 兼容性保证

- Workflow 新增代码全部在 `internal/workflow/` 包内
- 不修改任何已有 Agent 实现的代码
- 通过 `AGENT_TYPE=workflow` 或新增 API 端点启用
- `AGENT_TYPE` 默认值仍为 `graph`，不改变现有行为

---

## 7. 实施路线图

### 阶段 W1 — compose.Workflow 基础 (Days 1-2)

| # | 任务 | 产出 | 依赖 |
|---|------|------|------|
| 1 | Workflow 包结构 + 类型定义 | `internal/workflow/types.go` | 无 |
| 2 | Workflow 注册中心 | `internal/workflow/workflow.go` | #1 |
| 3 | 报告生成 Workflow | `internal/workflow/report_workflow.go` | #2 |
| 4 | 报告 Workflow 测试 | `internal/workflow/report_workflow_test.go` | #3 |
| 5 | HTTP 路由注册 | `cmd/agent/main.go` 修改 | #3 |
| 6 | RAG Workflow (Retriever 接口可选用简化版) | `internal/workflow/rag_workflow.go` | #2 |
| 7 | RAG Workflow 测试 | `internal/workflow/rag_workflow_test.go` | #6 |

**验证**: `go test ./internal/workflow/...` 通过, `curl /api/v1/workflow/report` 返回报告

### 阶段 W2 — ADK Agent 协作 (Days 3-5)

| # | 任务 | 产出 | 依赖 |
|---|------|------|------|
| 8 | Sequential Agent 写作 Workflow | `internal/workflow/writing_workflow.go` | #2 |
| 9 | 写作 Workflow 测试 | `internal/workflow/writing_workflow_test.go` | #8 |
| 10 | Parallel Agent 研究 Workflow | `internal/workflow/research_workflow.go` | #2 |
| 11 | 研究 Workflow 测试 | `internal/workflow/research_workflow_test.go` | #10 |
| 12 | Loop Agent 优化 Workflow | `internal/workflow/refine_workflow.go` | #2 |
| 13 | Workflow CLI 示例 | `cmd/workflow/main.go` | #8, #10 |
| 14 | 集成测试: 所有场景端到端 | `internal/workflow/workflow_test.go` | #3-#12 |

**验证**: 所有 4+ 场景端到端跑通, `go test ./...` 全部通过

### 阶段 W3 — 生产化 (Days 6-8)

| # | 任务 | 产出 | 依赖 |
|---|------|------|------|
| 15 | Workflow 级别 Callback | Callback 串联 | W2 |
| 16 | Checkpoint 持久化 | `internal/workflow/checkpoint.go` | W2 |
| 17 | 统一 Workflow API 端点 | `cmd/agent/main.go` | W2 |
| 18 | 文档更新 | README.md 新增 Workflow 章节 | W2 |
| 19 | 压力测试 | 并发 Workflow 调用 | #16 |

**验证**: 所有验收标准达成

---

## 8. 验收标准

| # | 标准 | 验证方式 |
|---|------|----------|
| 1 | `go test ./internal/workflow/...` 全部通过 | `go test -v -count=1 ./internal/workflow/...` |
| 2 | `go test ./...` 不破坏现有测试 | `go test ./...` (全覆盖) |
| 3 | 报告生成 Workflow: 输入 topic → 输出报告 | `curl /api/v1/workflow/report -d '{"topic":"Go并发"}'` |
| 4 | RAG Workflow: 输入 question → 输出答案 | `curl /api/v1/workflow/rag -d '{"question":"..."}'` |
| 5 | 多 Agent 写作: 输入主题 → 输出文章 | `curl /api/v1/workflow/writing` |
| 6 | 并行研究: 输入问题 → 返回综合结果 | `curl /api/v1/workflow/research` |
| 7 | `AGENT_TYPE=graph` 默认行为不变 | `go run ./cmd/agent/` 仍使用 Pregel Graph |
| 8 | 现有 50+ 测试全部通过 | `go test -race -count=1 ./...` |

---

## 9. 架构决策记录

### ADR-W001: Workflow 独立包

**状态**: 提议  
**上下文**: Workflow 是新的编排范式，应与现有 Agent 实现解耦  
**决策**: 所有 Workflow 代码放在 `internal/workflow/` 包，不侵入 `internal/agent/`  
**后果**: 清晰的责任边界，但需要在 `cmd/agent/main.go` 做少量路由注册

### ADR-W002: 字段映射使用组合结构体而非 map

**状态**: 提议  
**上下文**: compose.Workflow 支持字段级映射，需要节点有明确的类型  
**决策**: 每个 Workflow 节点定义自己的 Input/Output 结构体，通过 `WithFieldNameMapping` 映射  
**后果**: 类型安全、IDE 友好，但需要为每个 Workflow 定义中间类型

### ADR-W003: ADK Agent 协作优先于 compose.Workflow 用于多 Agent

**状态**: 提议  
**上下文**: 多 Agent 场景需要每个 Agent 拥有独立的 ReAct 循环和 Tool 调用能力  
**决策**: 多 Agent 协作使用 `adk.NewSequentialAgent` / `ParallelAgent` / `LoopAgent`  
**后果**: 获得 ADK 的完整能力(中断恢复、SessionValues、TurnLoop)，但依赖 ADK 包

---

## 10. 风险与缓解

| 风险 | 概率 | 影响 | 缓解措施 |
|------|------|------|----------|
| compose.Workflow API 变更 | 低 | 中 | 锁定 eino v0.9.x 版本 |
| ADK SequentialAgent 无 Memory 自动注入 | 中 | 低 | 通过 SessionValues 或外部 store 自行管理 |
| RAG Retriever 需要真实向量数据库 | 中 | 中 | W1 使用简化版内存 Retriever 做 demo |
| Workflow 场景与现有 Agent 功能重叠 | 低 | 低 | 明确定位: Workflow = 多步编排, Agent = 单步 ReAct |
