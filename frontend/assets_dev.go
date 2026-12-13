//go:build bindings || dev

package frontend

import "embed"

// Assets is unused when generating bindings or serving the Vite dev server.
// These builds must work before dist has been generated.
var Assets embed.FS
