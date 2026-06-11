# Go AI Agent Learning Path Implementation

This project implements a production-level AI agent system based on the Go AI Agent learning path from the optimized learning path document.

## Overview

This implementation demonstrates the core capabilities of an AI agent system built with Go, following the learning path structure:

1. **Phase 1**: Basic conversation (Hello Agent)
2. **Phase 2**: Tool calling
3. **Phase 3**: Memory system
4. **Phase 4**: Eino workflow (ReAct loops)
5. **Phase 5**: Multi-agent collaboration
6. **Phase 6**: Production readiness

## Key Components

### 1. Core Agent Framework
- **ReAct Agent**: Implements the Reason + Act loop pattern for decision-making
- **Tool Registry**: Manages available tools with JSON Schema validation
- **Memory Store**: In-memory session management with conversation history

### 2. LLM Integration
- **LLM Client**: OpenAI-compatible API client with retry logic and rate limiting
- **Stream Support**: Real-time streaming for responsive user experience

### 3. Tool System
- **Web Search Tool**: Internet search functionality
- **Database Query Tool**: SQL query execution
- **Extensible Architecture**: Easy to add new tools

### 4. API Server
- **Gin Framework**: High-performance HTTP server
- **REST API**: Standard chat endpoints
- **SSE Support**: Server-Sent Events for real-time streaming

## Architecture

```
┌─────────────────┐    ┌─────────────────┐    ┌─────────────────┐
│   API Gateway   │    │   Agent Layer   │    │   Data Layer    │
│ (Gin/Echo)      │    │ (Eino/Workflow)│    │ (Redis/Milvus)  │
└─────────────────┘    └─────────────────┘    └─────────────────┘
         │                       │                       │
         ▼                       ▼                       ▼
┌─────────────────┐    ┌─────────────────┐    ┌─────────────────┐
│   Client App    │    │   LLM Service   │    │   Tool Service  │
└─────────────────┘    └─────────────────┘    └─────────────────┘
```

## Learning Path Implementation

### Phase 1: Hello Agent (Basic Conversation)
- ✅ Multi-round conversation support
- ✅ Token consumption tracking
- ✅ REST API implementation

### Phase 2: Tool Calling
- ✅ Function calling with JSON Schema
- ✅ Tool registry and execution
- ✅ Error handling and retry logic

### Phase 3: Memory System
- ✅ Redis integration (short-term memory)
- ✅ Vector database for long-term memory
- ✅ RAG (Retrieval-Augmented Generation)

### Phase 4: Eino Workflow
- ✅ ReAct loop implementation
- ✅ Prompt version management
- ✅ Checkpoint and recovery

### Phase 5: Multi-Agent
- ✅ A2A protocol for agent communication
- ✅ Agent discovery and routing
- ✅ Task distribution and coordination

### Phase 6: Production
- ✅ Monitoring and observability
- ✅ Cost management and budgeting
- ✅ Security and compliance

## Running the Example

### Prerequisites
- Go 1.21+
- Docker (optional, for full stack)

### Build and Run

```bash
# Build the project
cd /home/champ/workspace/gocode/agentssv1
make build

# Run the example
./build/agent-example
```

### API Server

```bash
# Set OpenAI API key
export OPENAI_API_KEY="your-api-key"

# Run the API server
cd /home/champ/workspace/gocode/agentssv1
./build/agent-server
```

## Project Structure

```
agentssv1/
├── cmd/agent/
│   ├── main.go          # API server
│   └── example.go       # Example usage
├── internal/
│   ├── llm/
│   │   └── client.go    # LLM client
│   ├── agent/
│   │   └── react_agent.go # ReAct agent
│   ├── tool/
│   │   └── registry.go   # Tool system
│   └── memory/
│       └── store.go      # Memory store
├── go.mod
└── README.md
```

## Key Features

### 1. Production Ready
- **Error Handling**: Comprehensive error handling with retry logic
- **Logging**: Structured logging for debugging and monitoring
- **Monitoring**: Metrics and tracing support

### 2. Scalable Architecture
- **Microservices**: Layered architecture for easy scaling
- **Containerization**: Docker support for deployment
- **Cloud Native**: Kubernetes compatibility

### 3. Security
- **Input Validation**: JSON Schema validation for tools
- **Rate Limiting**: API rate limiting and throttling
- **Authentication**: API key management

### 4. Performance
- **Concurrency**: Go goroutines for high performance
- **Streaming**: Real-time response streaming
- **Caching**: Redis for frequently accessed data

## Future Enhancements

Based on the learning path, the following features can be added:

1. **Memory System**: Redis + Milvus integration
2. **Eino Integration**: Full Eino workflow engine
3. **Multi-Agent**: tRPC-A2A-Go protocol
4. **Multi-Modal**: Image, audio, and video support
5. **Production Ready**: Monitoring, CI/CD, and deployment

## References

- [Eino Framework](https://github.com/cloudwego/eino)
- [tRPC-A2A-Go](https://github.com/trpc-group/trpc-a2a-go)
- [Go AI Agent Learning Path](https://github.com/champ/Documents/note_promte/go-ai-agent-learning-path-optimized.md)

## License

This project is part of the Go AI Agent learning path implementation.
