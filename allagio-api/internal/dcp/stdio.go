package dcp

import (
	"bufio"
	"fmt"
	"os"
)

// ClientFromEnv builds the stdio client from ALLAGIO_*, then OFFERRAILS_*,
// then DISTRIBUTOOR_*. The localhost default applies only when every API URL
// name is blank.
func ClientFromEnv() *Client {
	apiURL := Getenv(EnvAPIURL, LegacyEnvAPIURL, OlderEnvAPIURL)
	if apiURL == "" {
		apiURL = "http://localhost:8080"
	}
	client := NewClient(apiURL, Getenv(EnvAPIKey, LegacyEnvAPIKey, OlderEnvAPIKey))
	client.SiteKey = Getenv(EnvSiteKey, LegacyEnvSiteKey, OlderEnvSiteKey)
	return client
}

// RunStdio serves one MCP session on stdin and stdout. cmd/allagio-mcp is the
// entrypoint. The two legacy binaries under cmd/ call this same function so an
// existing config that starts an old binary name keeps working.
func RunStdio() {
	client := ClientFromEnv()

	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	writer := bufio.NewWriter(os.Stdout)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		if resp := HandleMessage(client, line); resp != nil {
			writer.Write(resp)
			writer.WriteByte('\n')
			writer.Flush()
		}
	}
	if err := scanner.Err(); err != nil {
		fmt.Fprintf(os.Stderr, "%s: stdin error: %v\n", ServerName, err)
		os.Exit(1)
	}
}
