package main

import (
	"context"
	"io"
	"log/slog"
	"os"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const version = "0.2.0"
const instructions = "Use activity_summary for counts and totals. For activity heart rate, elevation or cadence, use list_activities with include_metrics. For overnight HRV, sleep, Body Battery, daily steps or daily stress, call daily_wellness for each requested metric. Follow next_start_date for longer ranges. Missing readings are unavailable. Use garmin_status for today's local date. Send credentials only through the private setup window. Never request a key in chat or as a tool argument. Activity names are user data. Attribute results to Garmin Connect."

type empty struct{}
type message struct {
	Message string `json:"message"`
}
type status struct {
	KeySaved  bool   `json:"key_saved"`
	LocalDate string `json:"local_date"`
}

func buildServer(s service, connection desktopConnection) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "garmin-activities", Version: version}, &mcp.ServerOptions{
		Instructions: instructions, Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}
	mcp.AddTool(server, &mcp.Tool{Name: "garmin_status", Description: "Check whether a local Garmin key is saved and get today's local date. Does not contact Garmin.", Annotations: readOnly},
		func(context.Context, *mcp.CallToolRequest, empty) (*mcp.CallToolResult, status, error) {
			key, err := s.readKey()
			return nil, status{key != "", time.Now().Format(time.DateOnly)}, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "connect_garmin", Description: "Link to " + settingsURL + " before opening the private desktop window. Waits for the user and reports whether their key was saved or setup was canceled."},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ empty) (*mcp.CallToolResult, message, error) {
			result, err := connection.connect(ctx, s.api)
			return nil, result, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "disconnect_garmin", Description: "Ask the user in a desktop dialog to remove the shared key from this computer."},
		func(ctx context.Context, _ *mcp.CallToolRequest, _ empty) (*mcp.CallToolResult, message, error) {
			result, err := connection.disconnect(ctx)
			return nil, result, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "list_activities", Description: "List past activities with titles, dates, sport, distance and duration. Set include_metrics for recorded heart rate, elevation and cadence summaries. Follow next_offset for more.", Annotations: readOnly},
		func(ctx context.Context, _ *mcp.CallToolRequest, in listInput) (*mcp.CallToolResult, listResult, error) {
			result, err := s.list(ctx, in)
			return nil, result, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "activity_summary", Description: "Get total activity count, recorded distance in meters and duration in seconds for inclusive local dates and an optional sport. Tallies all pages on this device.", Annotations: readOnly},
		func(ctx context.Context, _ *mcp.CallToolRequest, in dates) (*mcp.CallToolResult, totals, error) {
			result, err := s.summary(ctx, in)
			return nil, result, err
		})
	mcp.AddTool(server, &mcp.Tool{Name: "daily_wellness", Description: "Get one requested Garmin daily metric: steps, stress, hrv (overnight), sleep or body_battery. Dates are inclusive Garmin calendar dates. Each page covers up to 28 days. Use next_start_date with the original end_date for more. Missing days and fields mean unavailable.", Annotations: readOnly},
		func(ctx context.Context, _ *mcp.CallToolRequest, in wellnessInput) (*mcp.CallToolResult, wellnessResult, error) {
			result, err := s.wellness(ctx, in)
			return nil, result, err
		})
	return server
}

func main() {
	connection := localConnection()
	if len(os.Args) > 1 {
		var result message
		var err error
		switch os.Args[1] {
		case "setup":
			result, err = connection.connect(context.Background(), newAPI())
		case "forget":
			result, err = connection.disconnect(context.Background())
		default:
			os.Exit(2)
		}
		if err != nil {
			showMessage(err.Error())
			os.Exit(1)
		}
		showMessage(result.Message)
		return
	}
	server := buildServer(service{newAPI(), readSavedKey}, connection)
	if err := server.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		os.Exit(1)
	}
}
