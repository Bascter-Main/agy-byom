package ui

import "embed"

// Assets embeds the complete self-contained Web UI dashboard directly into the
// agy-byom single binary (zero external runtime or CDN dependencies).
//
//go:embed dist/*
var Assets embed.FS
