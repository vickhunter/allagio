package dcp

// Registry fields are the single source for the committed server.json and the
// public MCP server card. The two documents must not grow separate copies.

const (
	RegistrySchema      = "https://static.modelcontextprotocol.io/schemas/2025-12-11/server.schema.json"
	RegistryName        = "io.github.vickhunter/allagio"
	RegistryTitle       = "Allagio"
	RegistryDescription = "Free, open-source MCP server for AI agents to find and negotiate sponsorship offers."
	RegistryVersion     = "0.3.0"
	RegistryRepository  = "https://github.com/vickhunter/allagio"
	RegistrySource      = "github"
	RegistryRemoteURL   = "https://allagio.dev/mcp"
	RegistryTransport   = "streamable-http"
	HostedSearchTool    = "search"
	HostedFetchTool     = "fetch"
)

// ServerDocument is the MCP registry server.json. It has no packages entry:
// the npm package is not published yet.
type ServerDocument struct {
	Schema      string           `json:"$schema"`
	Name        string           `json:"name"`
	Title       string           `json:"title"`
	Description string           `json:"description"`
	Repository  ServerRepository `json:"repository"`
	Version     string           `json:"version"`
	Remotes     []ServerRemote   `json:"remotes"`
}

type ServerRepository struct {
	URL    string `json:"url"`
	Source string `json:"source"`
}

type ServerRemote struct {
	Type string `json:"type"`
	URL  string `json:"url"`
}

func RegistryServer() ServerDocument {
	return ServerDocument{
		Schema:      RegistrySchema,
		Name:        RegistryName,
		Title:       RegistryTitle,
		Description: RegistryDescription,
		Repository: ServerRepository{
			URL:    RegistryRepository,
			Source: RegistrySource,
		},
		Version: RegistryVersion,
		Remotes: []ServerRemote{{
			Type: RegistryTransport,
			URL:  RegistryRemoteURL,
		}},
	}
}

// CatalogToolNames is every tool the hosted server can expose. AllTools is the
// callable registry. search and fetch are the two hosted extras, named by the
// same constants the MCP server registers.
func CatalogToolNames() []string {
	seen := map[string]bool{}
	names := make([]string, 0, len(AllTools())+2)
	for _, tool := range AllTools() {
		if tool.Name == "" || seen[tool.Name] {
			continue
		}
		seen[tool.Name] = true
		names = append(names, tool.Name)
	}
	for _, name := range []string{HostedSearchTool, HostedFetchTool} {
		if seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	return names
}
