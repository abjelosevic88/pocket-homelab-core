package server

import "github.com/abjelosevic88/pocket-homelab-core/internal/mcpcatalog"

// The reviewed MCP tool catalog lives in internal/mcpcatalog (one file per
// domain); these names keep the gateway code reading as before.
type (
	mcpAppTool = mcpcatalog.Tool
	mcpFields  = mcpcatalog.Fields
)

var (
	mcpAppCatalog  = mcpcatalog.Catalog
	mcpChangePosts = mcpcatalog.ChangePosts
	mcpPathParams  = mcpcatalog.PathParams
)

func mcpOpKind(name, method string) string { return mcpcatalog.OpKind(name, method) }

func buildMCPAppCatalog() []*mcpAppTool { return mcpcatalog.Build() }

func compileMCPAppTool(op *mcpAppTool) *mcpAppTool { return mcpcatalog.Compile(op) }
