# agentssv1 Workflow 支持规划方案

> 基于 Eino v0.9.6 框架的 Workflow 能力设计
> 参考文档:
> - [Workflow 编排框架](https://www.cloudwego.io/zh/docs/eino/core_modules/chain_and_graph_orchestration/workflow_orchestration_framework/)
> - [ADK Agent 协作](https://www.cloudwego.io/zh/docs/eino/core_modules/eino_adk/agent_collaboration/)
> - [ReAct Agent 使用手册](https://www.cloudwego.io/zh/docs/eino/core_modules/flow_integration_components/react_agent_manual/)
> - [Cookbook](https://www.cloudwego.io/zh/docs/eino/cookbook/)

---

## 1. 为什么需要 Workflow

当前项目已有三种 Agent 实现：

| 实现 | 文件 | 能力边界 |
|------|------|----------|
| 手写 ReAct 循环 | `react_agent.go` | 单 Agent 循环调用 Tool |
| Eino Pregel Graph | `graph.go` | 有环图，ChatModel ↔ Tools 的 ReAct 循环 |
| ADK ChatModelAgent | `adk_agent.go` | 生产级单 Agent，支持中断/恢复 |

**缺少的是**：确定性、多步骤、多 Agent 协作的 **Workflow 编排**能力。

典型场景：用户问"帮我分析这份数据，然后画图，最后发邮件"

```
┌─────────┐   ┌─────────┐   ┌─────────┐
│ 数据分析 │ → │ 可视化  │ → │ 邮件发送 │
│ Agent   │   │ Agent   │   │ Agent   │
└─────────┘   └─────────┘   └─────────┘
```

Eino 提供两条 Workflow 路线：

```
                    ┌──────────────────────────────┐
                    │     Eino Workflow 能力        │
                    ├──────────────┬───────────────┤
                    │ compose.Workflow │ ADK Agent 协作 │
                    │ (低级编排 API) │ (高级 Agent API)│
                    └──────────────┴───────────────┘
```

---

## 2. 路线一: compose.Workflow — 确定性 DAG 编排

### 2.1 核心特性

| 特性 | 说明 |
|------|------|
| 图结构 | **有向无环图(DAG)**, 不支持环 |
| 节点触发 | `AllPredecessor` — 所有前驱完成才触发 |
| 数据映射 | **字段级别映射** — 节点输入可来自任意前驱的任意输出字段 |
| 控制/数据分离 | 控制流和数据流可以分开传递 |
| 类型安全 | 节点保持自身业务类型，通过映射组合 |
| 子图嵌套 | 可将其他 Graph/Chain/Workflow 嵌入为子节点 |

### 2.2 与 Graph 的核心区别

| 维度 | Graph | Workflow |
|------|-------|----------|
| 环 | ✅ 支持 | ❌ 不支持 |
| 类型对齐 | 节点间需类型一致 | 通过字段映射解耦 |
| 控制/数据流 | 绑定 | 可分离 |
| 触发模式 | 按边定义 | AllPredecessor |
| 适用场景 | ReAct 循环、Agent 自洽 | 确定性多步流水线 |

### 2.3 API 示例

```go
// 创建 Workflow
wf := compose.NewWorkflow[InputType, OutputType]()

// 添加节点 (保持各自的业务类型)
wf.AddLambdaNode("analyze", analyzeFunc)     // 输入: InputType, 输出: AnalysisResult
wf.AddLambdaNode("visualize", visualizeFunc)  // 输入: DataInput, 输出: ChartResult
wf.AddChatModelNode("summary", chatModel)     // 输入: []*schema.Message, 输出: *schema.Message

// 添加边 — 同时控制流 + 数据流
wf.AddEdge(compose.START, "analyze")
wf.AddEdge("analyze", "visualize",
    compose.WithFieldNameMapping(map[string]string{
        // analyze 输出的 DataField → visualize 输入的 InputField
        "DataField": "InputField",
    }),
)
wf.AddEdge("visualize", "summary",
    compose.WithFieldNameMapping(...),
)
wf.AddEdge("summary", compose.END)

// 编译执行
compiled, _ := wf.Compile(ctx)
result, _ := compiled.Invoke(ctx, &InputType{...})
```

### 2.4 字段映射详解

```go
// 场景: 节点A输出 structA, 节点B输入 structB
type AnalysisOutput struct {
    Summary  string   `json:"summary"`
    Data     []Point  `json:"data"`
    Metadata map[string]any
}

type VisualizeInput struct {
    Points []Point `json:"points"`
    Title  string  `json:"title"`
}

// 映射: AnalysisOutput.Summary → VisualizeInput.Title
//       AnalysisOutput.Data   → VisualizeInput.Points
wf.AddEdge("analyze", "visualize",
    compose.WithFieldNameMapping(map[string]string{
        "Summary": "Title",
        "Data":    "Points",
    }),
)
```

**嵌套字段映射**:
```go
type AOutput struct {
    Inner struct {
        Value string `json:"value"`
    } `json:"inner"`
}

type BInput struct {
    V string `json:"v"`
}

// 映射: Inner.Value → V
wf.AddEdge("a", "b",
    compose.WithFieldNameMapping(map[string]string{
        "Inner.Value": "V",
    }),
)
```

**控制流与数据流分离**:
```go
// 纯数据流: 引用前驱输出但不控制执行顺序
wf.AddEdge("source", "target",
    compose.WithDataFlow("FieldA", "FieldB"),
    // 不添加 compose.WithEdgeType(compose.EdgeTypeControl) → 默认控制+数据
)

// 纯控制流: 依赖执行顺序但不传数据
wf.AddEdge("source", "target",
    compose.WithEdgeType(compose.EdgeTypeControl),
)
```

---

## 3. 路线二: ADK Agent 协作 — 多 Agent Workflow

### 3.1 三种 Workflow Agent

| 类型 | 构造函数 | 行为 |
|------|----------|------|
| **Sequential** | `adk.NewSequentialAgent` | 按数组顺序依次执行子 Agent |
| **Parallel** | `adk.NewParallelAgent` | 并发执行所有子 Agent，全部完成后结束 |
| **Loop** | `adk.NewLoopAgent` | 循环执行子 Agent 序列，直到 BreakLoop 或超 MaxIterations |

### 3.2 Sequential Agent

```go
import "github.com/cloudwego/eino/adk"

// 创建三个子 Agent
analyst, _ := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
    Model:         cm,
    Instruction:   "你是数据分析师。分析用户提供的数据并输出分析结果。",
    ToolsConfig:   toolsConfig,
    MaxIterations: 10,
})

visualizer, _ := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
    Model:         cm,
    Instruction:   "你是数据可视化专家。根据分析结果生成图表描述。",
    ToolsConfig:   toolsConfig,
    MaxIterations: 10,
})

// 编排为 Sequential Workflow
sequentialAgent := adk.NewSequentialAgent([]adk.Agent{analyst, visualizer})
runner := adk.NewRunner(ctx, adk.RunnerConfig{Agent: sequentialAgent})
iter := runner.Query(ctx, "请分析这份销售数据并生成可视化报告")
```

### 3.3 Parallel Agent

```go
// 并发执行多个 Agent
parallelAgent := adk.NewParallelAgent([]adk.Agent{
    newsSearcher,   // 搜索新闻
    dataAnalyst,    // 分析数据
    factChecker,    // 事实核查
})
// 所有 Agent 执行完后才返回结果
runner := adk.NewRunner(ctx, adk.RunnerConfig{Agent: parallelAgent})
```

### 3.4 Loop Agent

```go
// 循环执行，直到满足条件
loopAgent := adk.NewLoopAgent(ctx, &adk.LoopAgentConfig{
    Agent:         []adk.Agent{reviewAgent, refineAgent},
    MaxIterations: 5,
})
```

### 3.5 跨 Agent 数据传递 — SessionValues

```go
// Agent A 中写入
adk.AddSessionValue(ctx, "analysis_result", analysisData)
adk.AddSessionValues(ctx, map[string]any{
    "status":  "completed",
    "confidence": 0.95,
})

// Agent B 中读取
val, ok := adk.GetSessionValue(ctx, "analysis_result")
```

### 3.6 中断与恢复

```go
// 创建带 Checkpoint 的 Runner
runner := adk.NewRunner(ctx, adk.RunnerConfig{
    Agent:           sequentialAgent,
    EnableStreaming: true,
    CheckPointStore: myStore, // 实现 CheckPointStore 接口
})

// 执行
iter := runner.Query(ctx, "long running workflow...")

// 中断后在另一个进程中恢复
newRunner := adk.NewRunner(ctx, adk.RunnerConfig{
    Agent:           sequentialAgent,
    CheckPointStore: myStore, // 相同的 store
})
// 恢复执行
iter = newRunner.Resume(ctx, checkpointID)
```

---

## 4. 场景设计: 在 agentssv1 中的落地方案

### 4.1 场景矩阵

| 场景 | 使用路线 | 说明 |
|------|----------|------|
| 单 Agent 对话 + Tool 调用 | 已有 ADK ChatModelAgent | 当前已实现 |
| ReAct 循环（手写控制） | Graph (有环) | `graph.go` 已实现 |
| 确定性多步处理流水线 | compose.Workflow | **新增** — 数据清洗→分析→报告 |
| 多 Agent 顺序协作 | ADK SequentialAgent | **新增** — 多角色协作 |
| 多 Agent 并发处理 | ADK ParallelAgent | **新增** — 并行搜索/核查 |
| 循环优化/精炼 | ADK LoopAgent | **新增** — 写作→评审→修改 |
| Agent + Workflow 混合 | ADK + Workflow 嵌套 | **新增** — 复杂业务场景 |

### 4.2 实战场景 1: 智能报告生成 (compose.Workflow)

```
用户请求 → [搜索信息] → [分析数据] → [生成报告] → [格式化输出]
              │             │             │
           WebSearch    DataQuery    ChatTemplate
              + LLM        + LLM       + ChatModel
```

```go
// workflow/report_workflow.go
type ReportInput struct {
    Topic string `json:"topic"`
}

type SearchOutput struct {
    Results string `json:"results"`
}

type AnalysisOutput struct {
    Summary string `json:"summary"`
    Insights []string `json:"insights"`
}

type ReportOutput struct {
    Report string `json:"report"`
}

func NewReportWorkflow(ctx context.Context, cm model.ChatModel) (
    compose.Runnable[*ReportInput, *ReportOutput], error,
) {
    wf := compose.NewWorkflow[*ReportInput, *ReportOutput]()

    // Node 1: 搜索节点
    searchNode := compose.InvokableLambda(func(ctx context.Context, input *ReportInput) (*SearchOutput, error) {
        // 调用 WebSearchTool
        results, _ := webSearchTool.InvokableRun(ctx, `{"query":"`+input.Topic+`"}`)
        return &SearchOutput{Results: results}, nil
    })

    // Node 2: 分析节点 (ChatModel)
    analysisNode := compose.InvokableLambda(func(ctx context.Context, input *SearchOutput) (*AnalysisOutput, error) {
        resp, _ := cm.Generate(ctx, []*schema.Message{
            schema.SystemMessage("你是一个数据分析师，请分析以下搜索结果并给出洞察。"),
            schema.UserMessage(input.Results),
        })
        return &AnalysisOutput{
            Summary:   resp.Content,
            Insights: []string{"insight1", "insight2"},
        }, nil
    })

    // Node 3: 报告生成节点
    reportNode := compose.InvokableLambda(func(ctx context.Context, input *AnalysisOutput) (*ReportOutput, error) {
        resp, _ := cm.Generate(ctx, []*schema.Message{
            schema.SystemMessage("根据分析结果生成专业报告。"),
            schema.UserMessage(fmt.Sprintf("摘要：%s\n洞察：%v", input.Summary, input.Insights)),
        })
        return &ReportOutput{Report: resp.Content}, nil
    })

    wf.AddLambdaNode("search", searchNode)
    wf.AddLambdaNode("analysis", analysisNode)
    wf.AddLambdaNode("report", reportNode)

    wf.AddEdge(compose.START, "search")
    wf.AddEdge("search", "analysis",
        compose.WithFieldNameMapping(map[string]string{"Results": "Results"}))
    wf.AddEdge("analysis", "report")
    wf.AddEdge("report", compose.END)

    return wf.Compile(ctx)
}
```

### 4.3 实战场景 2: 多 Agent 协作写作 (ADK SequentialAgent)

```
┌─────────┐   ┌─────────┐   ┌─────────┐
│ 研究员  │ → │ 写作者  │ → │ 编辑器  │
│ Agent   │   │ Agent   │   │ Agent   │
└─────────┘   └─────────┘   └─────────┘
```

```go
// workflow/collaborative_writing.go
func NewWritingWorkflow(ctx context.Context, cm model.ToolCallingChatModel, tools ...tool.BaseTool) (adk.Agent, error) {
    researcher, _ := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
        Model:         cm,
        Instruction:   "你是研究助手。搜索和分析相关信息，输出研究结果到 SessionValues[research]",
        ToolsConfig:   adk.ToolsConfig{ToolsNodeConfig: compose.ToolsNodeConfig{Tools: tools}},
        MaxIterations: 10,
    })

    writer, _ := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
        Model:         cm,
        Instruction:   "你是专业写作者。从 SessionValues[research] 获取研究结果，撰写文章。",
        MaxIterations: 10,
    })

    editor, _ := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
        Model:         cm,
        Instruction:   "你是编辑。检查文章质量，修正语法和逻辑问题。",
        MaxIterations: 10,
    })

    return adk.NewSequentialAgent([]adk.Agent{researcher, writer, editor}), nil
}
```

### 4.4 实战场景 3: RAG 流水线 (compose.Workflow)

```
┌──────────┐   ┌──────────┐   ┌──────────┐   ┌──────────┐
│ 查询重写 │ → │ 文档检索 │ → │ 上下文   │ → │ 答案生成 │
│ (LLM)   │   │(Retriever)│   │ 组装    │   │(ChatModel)│
└──────────┘   └──────────┘   └──────────┘   └──────────┘
```

```go
// workflow/rag_workflow.go
func NewRAGWorkflow(ctx context.Context, cm model.ChatModel, retriever compose.Runnable[string, []*schema.Document]) (
    compose.Runnable[*RAGInput, *RAGOutput], error,
) {
    wf := compose.NewWorkflow[*RAGInput, *RAGOutput]()

    // 查询重写
    rewriteNode := compose.InvokableLambda(func(ctx context.Context, input *RAGInput) (string, error) {
        resp, _ := cm.Generate(ctx, []*schema.Message{
            schema.SystemMessage("将用户问题重写为搜索引擎友好的查询。只输出查询，不要其他内容。"),
            schema.UserMessage(input.Question),
        })
        return resp.Content, nil
    })

    wf.AddLambdaNode("rewrite", rewriteNode)
    wf.AddEdge(compose.START, "rewrite")

    // 文档检索 (嵌入 Retriever 子图)
    wf.AddGraphNode("retrieve", retriever)
    wf.AddEdge("rewrite", "retrieve")

    // 答案生成
    answerNode := compose.InvokableLambda(func(ctx context.Context, input struct {
        Question string
        Docs     []*schema.Document
    }) (*RAGOutput, error) {
        ctxBuilder := &strings.Builder{}
        for _, d := range input.Docs {
            ctxBuilder.WriteString(d.Content + "\n")
        }
        resp, _ := cm.Generate(ctx, []*schema.Message{
            schema.SystemMessage(fmt.Sprintf("基于以下上下文回答问题：\n%s", ctxBuilder.String())),
            schema.UserMessage(input.Question),
        })
        return &RAGOutput{Answer: resp.Content}, nil
    })

    wf.AddLambdaNode("answer", answerNode)
    // 字段映射: retriever 的输出 []*schema.Document → answer 的 Docs 字段
    wf.AddEdge("retrieve", "answer",
        compose.WithFieldNameMapping(map[string]string{"": "Docs"}),
    )
    wf.AddEdge("answer", compose.END)

    return wf.Compile(ctx)
}
```

### 4.5 实战场景 4: 并行信息收集 (ADK ParallelAgent)

```
    ┌─────────────────────┐
    │     用户问题         │
    └────────┬────────────┘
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
// workflow/parallel_research.go
func NewResearchWorkflow(ctx context.Context, cm model.ToolCallingChatModel, tools ...tool.BaseTool) (adk.Agent, error) {
    newsAgent, _ := adk.NewChatModelAgent(...)   // 新闻搜索
    wikiAgent, _ := adk.NewChatModelAgent(...)    // 百科搜索
    scholarAgent, _ := adk.NewChatModelAgent(...) // 学术搜索

    // 并行搜索
    parallel := adk.NewParallelAgent([]adk.Agent{newsAgent, wikiAgent, scholarAgent})

    // 汇总
    summaryAgent, _ := adk.NewChatModelAgent(ctx, &adk.ChatModelAgentConfig{
        Model:       cm,
        Instruction: "综合所有搜索结果给出完整回答。",
    })

    // 先并行后汇总
    return adk.NewSequentialAgent([]adk.Agent{parallel, summaryAgent}), nil
}
```

---

## 5. 项目结构变更

### 5.1 新增目录结构

```
agentssv1/
├── internal/
│   ├── workflow/                    # 【新增】Workflow 编排
│   │   ├── workflow.go              # Workflow 注册中心 & 工厂
│   │   ├── workflow_test.go         # Workflow 测试
│   │   ├── report_workflow.go       # 场景1: 智能报告生成 (compose.Workflow)
│   │   ├── report_workflow_test.go
│   │   ├── collaborative_writing.go # 场景2: 多 Agent 协作写作 (ADK Sequential)
│   │   ├── collaborative_writing_test.go
│   │   ├── rag_workflow.go          # 场景3: RAG 流水线 (compose.Workflow)
│   │   ├── rag_workflow_test.go
│   │   ├── research_workflow.go     # 场景4: 并行信息收集 (ADK Parallel)
│   │   └── research_workflow_test.go
│   ├── agent/                       # 【已有】Agent 实现保持不变
│   │   ├── react_agent.go
│   │   ├── graph.go
│   │   └── adk_agent.go
│   └── ...
├── cmd/
│   ├── agent/main.go                # 【修改】注册 Workflow 路由
│   └── workflow/                    # 【新增】Workflow CLI 示例
│       └── main.go
├── docs/
│   └── workflow_plan.md             # 本规划文档
└── ...
```

### 5.2 新增 API 端点

```go
// cmd/agent/main.go 新增路由
r.POST("/api/v1/workflow/report", handleReportWorkflow)        // 场景1
r.POST("/api/v1/workflow/writing", handleWritingWorkflow)      // 场景2
r.POST("/api/v1/workflow/rag", handleRAGWorkflow)              // 场景3
r.POST("/api/v1/workflow/research", handleResearchWorkflow)    // 场景4
```

---

## 6. 实施路线图

### 阶段 P2.5 — Workflow 基础 (Days 1-3)

| # | 任务 | 文件 | 依赖 |
|---|------|------|------|
| 1 | 创建 Workflow 注册中心 | `internal/workflow/workflow.go` | 无 |
| 2 | 实现报告生成 Workflow | `internal/workflow/report_workflow.go` | #1 |
| 3 | 实现 RAG Workflow | `internal/workflow/rag_workflow.go` | #1 |
| 4 | 单元测试 | `*_test.go` | #2, #3 |
| 5 | 注册 HTTP 路由 | `cmd/agent/main.go` | #2, #3 |

### 阶段 P2.6 — ADK Agent 协作 (Days 4-6)

| # | 任务 | 文件 | 依赖 |
|---|------|------|------|
| 6 | 修复 ADKAgent memory 集成 | `internal/agent/adk_agent.go` | 无 |
| 7 | 实现 Sequential Agent 写作 | `internal/workflow/collaborative_writing.go` | #6 |
| 8 | 实现 Parallel Agent 研究 | `internal/workflow/research_workflow.go` | #6 |
| 9 | ADK Run 事件流处理优化 | `internal/agent/adk_agent.go` | #6 |
| 10 | 单元测试 + 集成测试 | `*_test.go` | #7, #8 |

### 阶段 P2.7 — 生产化 (Days 7-9)

| # | 任务 | 文件 | 依赖 |
|---|------|------|------|
| 11 | Checkpoint Store 集成 | `internal/workflow/checkpoint.go` | #6 |
| 12 | Workflow Callback 可观测 | `internal/workflow/callbacks.go` | 已有 callback handler |
| 13 | Workflow CLI 示例 | `cmd/workflow/main.go` | #7, #8 |
| 14 | 文档更新 | `README.md` | 全部 |

---

## 7. 技术决策

### 7.1 何时用 compose.Workflow vs ADK Agent

| 条件 | 选择 | 原因 |
|------|------|------|
| 流程固定、无环 | compose.Workflow | 字段级映射更灵活 |
| 节点是纯业务函数 | compose.Workflow | 保持函数原始类型签名 |
| 需要强类型安全 | compose.Workflow | 编译期类型检查 |
| 多 Agent 独立决策 | ADK Agent 协作 | 每个 Agent 有自己的 ReAct 循环 |
| Agent 间通过对话协作 | ADK Agent 协作 | 消息传递自然 |
| 需要中断/恢复 | ADK Runner | CheckPoint 原生支持 |
| 混合场景 | 两者嵌套 | Workflow 节点可嵌入 Agent |

### 7.2 与已有代码的关系

```
已有代码                        新增 Workflow
─────────────                  ──────────────
internal/llm/eino_client.go ──→ 复用 ChatModel 工厂
internal/tool/registry.go   ──→ 复用 Tool 注册中心
internal/memory/store.go    ──→ Workflow 间状态可复用
internal/callbacks/handler.go ─→ Workflow Callback 可观测
internal/agent/adk_agent.go ──→ ADK Agent 作为 Workflow 子节点
internal/agent/graph.go     ──→ Graph 可作为 Workflow 子图
```

### 7.3 兼容性说明

- Workflow 路线 **完全兼容** 现有 Agent 实现
- 所有新增代码放在 `internal/workflow/` 包中
- 不影响现有 `cmd/agent/main.go` 的功能
- 额外注册的 Workflow API 端点可通过配置开关

---

## 8. 验收标准

1. ✅ `go test ./internal/workflow/...` 全部通过
2. ✅ `curl -X POST /api/v1/workflow/report -d '{"topic":"..."}'` 返回报告
3. ✅ `curl -X POST /api/v1/workflow/rag -d '{"question":"..."}'` 返回 RAG 答案
4. ✅ ADK Sequential/Parallel Agent 正确执行多 Agent 协作
5. ✅ Checkpoint 中断后可在新进程中恢复
6. ✅ Callback 日志包含 Workflow 粒度的 trace
7. ✅ 不破坏现有 Agent 实现的任何测试
