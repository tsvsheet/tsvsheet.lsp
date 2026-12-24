module github.com/tsvsheet/tsvsheet.lsp

go 1.27.0

// GPL-licensed early history; the module is MIT from v0.3.1 onward.
retract [v0.1.0, v0.3.0]

require (
	github.com/gomatic/go-app v0.9.0
	github.com/gomatic/go-error v0.3.19
	github.com/gomatic/go-log v0.4.0
	github.com/stretchr/testify v1.12.1
	github.com/tsvsheet/go-tsvsheet v0.28.0
	github.com/urfave/cli/v3 v3.14.0
	go.lsp.dev/jsonrpc2 v1.0.1
	go.lsp.dev/protocol v1.0.1
	go.lsp.dev/uri v1.0.1
)

require (
	github.com/antlr4-go/antlr/v4 v4.13.1 // indirect
	github.com/go-json-experiment/json v0.0.0-20260623181947-01eb4420fa68 // indirect
	github.com/gomatic/go-output v0.4.0 // indirect
	github.com/tsvsheet/go-isnow v0.1.10 // indirect
	go.yaml.in/yaml/v3 v3.0.5 // indirect
	golang.org/x/exp v0.0.0-20260727155853-b88d891fe743 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
)
