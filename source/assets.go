package main

import (
	"embed"
	"io/fs"
)

//go:embed web/* assets/core_domains.txt assets/icon.ico assets/icon.png assets/icon.svg
var embeddedFS embed.FS

func mustAsset(name string) []byte {
	b, err := fs.ReadFile(embeddedFS, name)
	if err != nil {
		panic("missing embedded asset " + name + ": " + err.Error())
	}
	return b
}

var (
	coreDomainsData = mustAsset("assets/core_domains.txt")
	iconICOData     = mustAsset("assets/icon.ico")
	iconPNGData     = mustAsset("assets/icon.png")
	iconSVGData     = mustAsset("assets/icon.svg")
)

func webSubFS() fs.FS {
	sub, err := fs.Sub(embeddedFS, "web")
	if err != nil {
		panic(err)
	}
	return sub
}
