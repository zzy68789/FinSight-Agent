//go:build ui

// Package web 将 Vite 产物封装为只读文件系统，运行时无 Node 依赖。
package web

import (
	"embed"
	"io/fs"
)

//go:embed dist
var bundle embed.FS

func Static() fs.FS {
	root, err := fs.Sub(bundle, "dist")
	if err != nil {
		panic(err)
	}
	return root
}
