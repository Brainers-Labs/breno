package cmd

import (
	"bufio"
	"encoding/json"
	"os"

	"github.com/spf13/cobra"
)

var (
	serveCmd = &cobra.Command{
		Use:   "serve",
		Short: "Start service listeners: MCP gateways",
	}

	serveMcpCmd = &cobra.Command{
		Use:   "mcp",
		Short: "Start the BrainersOS Model Context Protocol (MCP) server on stdio transport",
		Run: func(cmd *cobra.Command, args []string) {
			globalCtx.Logger.Println("Starting MCP stdio server proxy...")

			scanner := bufio.NewScanner(os.Stdin)

			for scanner.Scan() {
				line := scanner.Bytes()
				if len(line) == 0 {
					continue
				}

				var rawMsg map[string]interface{}
				if err := json.Unmarshal(line, &rawMsg); err != nil {
					continue
				}

				respBytes, err := globalCtx.Client.Post("/mcp/rpc", rawMsg)
				if err != nil {
					continue
				}

				_, _ = os.Stdout.Write(respBytes)
				_, _ = os.Stdout.Write([]byte("\n"))
			}
		},
	}
)

func init() {
	serveCmd.AddCommand(serveMcpCmd)
	rootCmd.AddCommand(serveCmd)
}
