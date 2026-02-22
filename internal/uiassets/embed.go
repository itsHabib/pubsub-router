package uiassets

import "embed"

// FS holds the embedded Admin UI static assets built by `npm run build`.
// The dist/ directory is populated by the ui-build Makefile target.
//
//go:embed all:dist
var FS embed.FS
