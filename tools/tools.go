// Package tools holds no code. Its go.mod pins each tool that runs as `go -C tools tool <tool>`,
// so a checker's requirements stay out of the CLI's build graph. The package exists because
// `go vet ./...` refuses a module with no package.
package tools
