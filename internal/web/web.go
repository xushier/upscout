package web

import (
	"embed"
	"io/fs"
)

//go:embed all:dist
var files embed.FS

// FS 返回内嵌的静态资源文件系统。
func FS() (fs.FS, error) {
	return fs.Sub(files, "dist")
}
