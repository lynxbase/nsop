// Package nsop holds the files of the repository root that the binary
// embeds.
package nsop

import _ "embed"

// LLMs is llms.txt, the description of nsop for AI agents that the server
// answers at /llms.txt.
//
//go:embed llms.txt
var LLMs string
