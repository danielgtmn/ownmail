//go:build !webui

package webui

import "io/fs"

// FS returns nil: this build does not include the web app (build with -tags webui after building web/ into internal/webui/dist).
func FS() fs.FS { return nil }
