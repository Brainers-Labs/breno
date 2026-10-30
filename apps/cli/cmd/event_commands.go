package cmd

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/spf13/cobra"
)

var (
	pubType        string
	pubPayload     string
	pubSubject     string
	replayAggID    string
	replayAggType  string
	triggerPattern string
	triggerName    string
)

var eventsCmd = &cobra.Command{
	Use:   "events",
	Short: "Manage and interact with the Enterprise Nervous System (ENS)",
}

var eventsListenCmd = &cobra.Command{
	Use:   "listen",
	Short: "Subscribe to real-time Server-Sent Events (SSE) stream",
	Run: func(cmd *cobra.Command, args []string) {
		streamURL := globalCtx.Client.GetBaseURL() + "/events/stream"
		fmt.Printf("Subscribing to live event stream at: %s\n", streamURL)
		fmt.Println("Listening for events... (Press Ctrl+C to exit)")

		req, err := http.NewRequest("GET", streamURL, nil)
		if err != nil {
			fmt.Printf("Failed to create request: %v\n", err)
			return
		}
		req.Header.Set("Accept", "text/event-stream")
		// The stream sits behind the session middleware; without the stored
		// session token the API answers 401 — surface that honestly.
		if tok := globalCtx.Client.GetToken(); tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			fmt.Printf("Connection error: %v\n", err)
			return
		}
		defer resp.Body.Close()

		reader := bufio.NewReader(resp.Body)
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				fmt.Printf("Stream disconnected: %v\n", err)
				return
			}
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			if strings.HasPrefix(line, "data:") {
				dataJSON := strings.TrimPrefix(line, "data:")
				var event map[string]interface{}
				_ = json.Unmarshal([]byte(dataJSON), &event)
				pretty, _ := json.MarshalIndent(event, "", "  ")
				fmt.Printf("\n[EVENT RECEIVED] %v\n%s\n", event["type"], string(pretty))
			}
		}
	},
}

var eventsPublishCmd = &cobra.Command{
	Use:   "publish",
	Short: "Manually publish a CloudEvent payload to the ENS",
	Run: func(cmd *cobra.Command, args []string) {
		if pubType == "" || pubPayload == "" || pubSubject == "" {
			fmt.Println("Error: --type, --subject and --payload are required")
			return
		}

		var rawData map[string]interface{}
		if err := json.Unmarshal([]byte(pubPayload), &rawData); err != nil {
			fmt.Printf("Error: invalid JSON payload: %v\n", err)
			return
		}

		payloadMap := map[string]interface{}{
			"type":    pubType,
			"subject": pubSubject,
			"data":    rawData,
		}

		respBytes, err := globalCtx.Client.Post("/events/publish", payloadMap)
		if err != nil {
			globalCtx.Renderer.Render(nil, err)
			return
		}

		fmt.Println("Event published successfully!")
		fmt.Println(string(respBytes))
	},
}

var eventsReplayCmd = &cobra.Command{
	Use:   "replay",
	Short: "Replay aggregate events version history",
	Run: func(cmd *cobra.Command, args []string) {
		if replayAggID == "" || replayAggType == "" {
			fmt.Println("Error: --aggregate and --type flags are required")
			return
		}
		params := url.Values{}
		params.Set("aggregate_id", replayAggID)
		params.Set("aggregate_type", replayAggType)

		respBytes, err := globalCtx.Client.Get("/events/replay?"+params.Encode(), nil)
		if err != nil {
			globalCtx.Renderer.Render(nil, err)
			return
		}

		fmt.Printf("=== Replay of %s:%s ===\n", replayAggType, replayAggID)
		var result map[string]interface{}
		_ = json.Unmarshal(respBytes, &result)
		pretty, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(pretty))
	},
}

var eventsTraceCmd = &cobra.Command{
	Use:   "trace [correlation-id]",
	Short: "Trace causation events timeline by correlation ID",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		corrID := args[0]
		respBytes, err := globalCtx.Client.Get("/events/trace/"+corrID, nil)
		if err != nil {
			globalCtx.Renderer.Render(nil, err)
			return
		}
		fmt.Printf("=== Event Causation Trace for %s ===\n", corrID)
		var result interface{}
		_ = json.Unmarshal(respBytes, &result)
		pretty, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(pretty))
	},
}

var eventsInspectCmd = &cobra.Command{
	Use:   "inspect",
	Short: "Inspect Dead Letter Queue (DLQ) failures logs",
	Run: func(cmd *cobra.Command, args []string) {
		respBytes, err := globalCtx.Client.Get("/events/dlq", nil)
		if err != nil {
			globalCtx.Renderer.Render(nil, err)
			return
		}
		fmt.Println("=== Dead Letter Queue (DLQ) Failures Log ===")
		var result interface{}
		_ = json.Unmarshal(respBytes, &result)
		pretty, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(pretty))
	},
}

var eventsMetricsCmd = &cobra.Command{
	Use:   "metrics",
	Short: "View event throughput and routing trigger rules status",
	Run: func(cmd *cobra.Command, args []string) {
		respBytes, err := globalCtx.Client.Get("/events/triggers", nil)
		if err != nil {
			globalCtx.Renderer.Render(nil, err)
			return
		}
		fmt.Println("=== Registered Routing Trigger Rules ===")
		var result interface{}
		_ = json.Unmarshal(respBytes, &result)
		pretty, _ := json.MarshalIndent(result, "", "  ")
		fmt.Println(string(pretty))
	},
}

func init() {
	eventsPublishCmd.Flags().StringVar(&pubType, "type", "", "CloudEvent type taxonomy")
	eventsPublishCmd.Flags().StringVar(&pubSubject, "subject", "", "Target aggregate subject ID")
	eventsPublishCmd.Flags().StringVar(&pubPayload, "payload", "", "JSON format data payload")

	eventsReplayCmd.Flags().StringVar(&replayAggID, "aggregate", "", "Aggregate root UUID")
	eventsReplayCmd.Flags().StringVar(&replayAggType, "type", "", "Aggregate root class type")

	eventsCmd.AddCommand(eventsListenCmd)
	eventsCmd.AddCommand(eventsPublishCmd)
	eventsCmd.AddCommand(eventsReplayCmd)
	eventsCmd.AddCommand(eventsTraceCmd)
	eventsCmd.AddCommand(eventsInspectCmd)
	eventsCmd.AddCommand(eventsMetricsCmd)

	rootCmd.AddCommand(eventsCmd)
}
