package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func main() {
	ctx := context.Background()

	// Auth once at startup
	token, config, err := getAuthClient(ctx)
	if err != nil {
		log.Fatalf("Auth failed: %v", err)
	}

	gmailSvc, err := newGmailService(ctx, config, token)
	if err != nil {
		log.Fatalf("Gmail service failed: %v", err)
	}

	// Create MCP server
	s := server.NewMCPServer(
		"gmail-readonly",
		"1.0.0",
	)

	// Tool: list_emails
	listTool := mcp.NewTool("list_emails",
		mcp.WithDescription("List recent emails from Gmail inbox"),
		mcp.WithNumber("max_results",
			mcp.Description("Number of emails to return (default 10)"),
		),
		mcp.WithString("query",
			mcp.Description(`Gmail search query, e.g. "is:unread" or "from:boss@company.com"`),
		),
	)
	s.AddTool(listTool, func(args map[string]interface{}) (*mcp.CallToolResult, error) {
		maxResults := int64(10)
		if v, ok := args["max_results"].(float64); ok && v > 0 {
			maxResults = int64(v)
		}
		query := ""
		if v, ok := args["query"].(string); ok {
			query = v
		}

		emails, err := listEmails(gmailSvc, maxResults, query)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Error: %v", err)), nil
		}

		out, _ := json.MarshalIndent(emails, "", "  ")
		return mcp.NewToolResultText(string(out)), nil
	})

	// Tool: get_email
	getTool := mcp.NewTool("get_email",
		mcp.WithDescription("Get the full body of an email by its ID"),
		mcp.WithString("message_id",
			mcp.Required(),
			mcp.Description("The Gmail message ID"),
		),
	)
	s.AddTool(getTool, func(args map[string]interface{}) (*mcp.CallToolResult, error) {
		messageID, ok := args["message_id"].(string)
		if !ok || messageID == "" {
			return mcp.NewToolResultError("message_id is required"), nil
		}

		email, err := getEmail(gmailSvc, messageID)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("Error: %v", err)), nil
		}

		out, _ := json.MarshalIndent(email, "", "  ")
		return mcp.NewToolResultText(string(out)), nil
	})

	// Run over stdio (standard MCP transport)
	if err := server.ServeStdio(s); err != nil {
		log.Fatalf("Server error: %v", err)
	}
}
