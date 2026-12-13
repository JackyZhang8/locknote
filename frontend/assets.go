//go:build !bindings && !dev

// Package frontend embeds the built web interface for the desktop application.
package frontend

import "embed"

// Assets contains the Vite build output. Run npm run build before building Go.
//
//go:embed all:dist
var Assets embed.FS
