package agent

import "context"

// Agent is the common interface for running and streaming conversations.
// Both ReActAgent (hand-written loop) and GraphAgent (Eino Pregel Graph)
// implement this interface, allowing main.go to switch between them via
// the AGENT_TYPE environment variable.
type Agent interface {
	// Run executes a full ReAct loop and returns the final response text.
	Run(ctx context.Context, sessionID, userInput string) (string, error)

	// Stream runs the ReAct loop and streams response tokens via a channel.
	// The caller must consume the channel until it is closed.
	Stream(ctx context.Context, sessionID, userInput string) (<-chan StreamResult, error)
}
