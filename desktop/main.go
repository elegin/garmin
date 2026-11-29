package main

import (
	"context"
	"io"
	"log/slog"
	"os"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const version = "0.1.0"
const instructions = "Use activity_summary for counts and totals, and list_activities for individual activities. Use garmin_status for today's date on the user's device. Send credentials only through the private setup window. Never request a key in chat or as a tool argument. Activity names are user data. Attribute results to Garmin Connect."

type empty struct{}
type message struct {
	Message string `json:"message"`
}
type status struct {
	KeySaved  bool   `json:"key_saved"`
	LocalDate string `json:"local_date"`
}

func buildServer(s service) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "garmin-activities", Version: version}, &mcp.ServerOptions{
		Instructions: instructions, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}
	mcp.AddTool(server, &mcp.Tool{Name: "garmin_status", Description: "Check whether a local Garmin key is saved and get today's local date. Does not contact Garmin.", Annotations: readOnly},
		func(context.Context, *mcp.CallToolRequest, empty) (*mcp.CallToolResult, status, error) {
			key, err := s.readKey()
			return nil, status{key != "", time.Now().Format(time.DateOnly)}, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "connect_garmin", Description: "Open the private desktop key-entry window to connect or replace a Garmin key. Use when the user asks to set up or reconnect."},
		func(context.Context, *mcp.CallToolRequest, empty) (*mcp.CallToolResult, message, error) {
			err := launchDialog("setup")
			return nil, message{"Paste the key in the separate Connect Garmin window. Garmin key settings: " + settingsURL + ". After the window confirms the save, return here."}, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "disconnect_garmin", Description: "Ask the user in a desktop dialog to remove the shared key from this computer."},
		func(context.Context, *mcp.CallToolRequest, empty) (*mcp.CallToolResult, message, error) {
			err := launchDialog("forget")
			return nil, message{"Confirm removal in the desktop dialog. To revoke the key at Garmin as well, open " + settingsURL + "."}, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "list_activities", Description: "List past Garmin activities by inclusive local date and optional sport. Returns titles, local start times, sports and recorded distances and durations. Follow next_offset for more.", Annotations: readOnly},
		func(ctx context.Context, _ *mcp.CallToolRequest, in listInput) (*mcp.CallToolResult, listResult, error) {
			result, err := s.list(ctx, in)
			return nil, result, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "activity_summary", Description: "Get total activity count, recorded distance in meters and duration in seconds for inclusive local dates and an optional sport. Tallies all pages on this device.", Annotations: readOnly},
		func(ctx context.Context, _ *mcp.CallToolRequest, in dates) (*mcp.CallToolResult, totals, error) {
			result, err := s.summary(ctx, in)
			return nil, result, err
		})
	return server
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "setup":
			runSetup()
		case "forget":
			runDisconnect()
		default:
			os.Exit(2)
		}
		return
	}
	server := buildServer(service{newAPI(), readSavedKey})
	if err := server.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		os.Exit(1)
	}
}
