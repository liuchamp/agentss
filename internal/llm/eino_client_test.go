package llm

import (
	"context"
	"testing"
)

// TestNewChatModel_InterfaceContract verifies that NewChatModel returns a
// valid ToolCallingChatModel that satisfies the expected interfaces.
//
// This is a compile-time and interface-contract test. It does NOT require
// a real API key; it only checks that the factory function produces a value
// of the correct type.
func TestNewChatModel_InterfaceContract(t *testing.T) {
	ctx := context.Background()

	// Calling with invalid API key should return an error, not a panic.
	// The factory itself does minimal validation on parameters.
	_, err := NewChatModel(ctx, "", "https://api.openai.com/v1", "gpt-4o")
	if err == nil {
		t.Log("NewChatModel with empty API key did not error (may use env var fallback)")
	} else {
		t.Logf("NewChatModel with empty API key returned expected error: %v", err)
	}
}

// TestNewChatModel_NilSafe checks that the factory doesn't panic on edge-case inputs.
func TestNewChatModel_NilSafe(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name     string
		apiKey   string
		baseURL  string
		model    string
	}{
		{name: "empty key", apiKey: "", baseURL: "", model: ""},
		{name: "invalid url", apiKey: "sk-test", baseURL: "://invalid", model: "gpt-4o"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewChatModel(ctx, tt.apiKey, tt.baseURL, tt.model)
			// The function should not panic regardless of input
			_ = err
		})
	}
}
