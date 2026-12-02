// Package upscout 暴露构建时内嵌的 CHANGELOG 资源。
package upscout

import "embed"

//go:embed CHANGELOG.md
var ChangelogFS embed.FS
