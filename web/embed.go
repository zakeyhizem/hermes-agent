package web

import (
	"embed"
	"io/fs"
)

//go:embed index.html assets/*
var EmbeddedFS embed.FS

func GetFS() fs.FS {
	return EmbeddedFS
}
