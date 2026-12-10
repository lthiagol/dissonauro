// Package lua carries the launcher (lua/dissonauro/*.lua) inside the binary,
// so `dissonauro install` can write it on any machine (docs/distribution.md).
package lua

import "embed"

// Files holds dissonauro/*.lua. version.lua is not among them: install writes
// it with the binary's version.
//
//go:embed dissonauro/*.lua
var Files embed.FS
