package main

import (
	"os"

	"github.com/Zovaris/smithy/apps/cli/internal/data/artifact"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/daemon"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/mcp"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/tui/kit"
)

func registerArtifact() {
	register("artifact", harnessSummary["artifact"], artifact.Usage, "--title= --id= --json", func(args []string) int {
		return artifact.Main(args, artifact.Page{Agent: os.Getenv("SMITHY_MEMORY_AGENT"), Session: os.Getenv("SMITHY_SESSION"), Tell: daemon.TellArtifact},
			daemon.ArtifactLink, func(p string) (string, error) { return daemon.OpenArtifact(p, kit.OpenURL) }, os.Stdin, os.Stdout, os.Stderr)
	})
	registerSub("artifact", "add", "--title= --id=")
	registerSub("artifact", "open", "")
	registerSub("artifact", "list", "--json")
	registerSub("artifact", "rm", "")
}

func artifactTool(cwd string) mcp.Tool {
	return mcp.ArtifactTool(func() mcp.Publisher {
		return mcp.Publisher{Folder: cwd, Agent: os.Getenv("SMITHY_MEMORY_AGENT"), Session: os.Getenv("SMITHY_SESSION"), Link: daemon.ArtifactLink, Tell: daemon.TellArtifact}
	})
}
