package mcpserver

import (
	"database/sql"
	"errors"
	"fmt"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
)

func TestLookupError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{"no rows", sql.ErrNoRows, "project 999999 not found"},
		{"wrapped no rows", fmt.Errorf("failed to get: %w", sql.ErrNoRows), "project 999999 not found"},
		{"other error", errors.New("connection refused"), "failed to load project 999999: connection refused"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := lookupError("project", int64(999999), tt.err)
			if !result.IsError {
				t.Fatal("expected an error result")
			}
			text, ok := result.Content[0].(mcp.TextContent)
			if !ok {
				t.Fatalf("expected text content, got %T", result.Content[0])
			}
			if text.Text != tt.want {
				t.Errorf("got %q, want %q", text.Text, tt.want)
			}
		})
	}
}
