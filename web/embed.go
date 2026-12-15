// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

// Package web embeds the static HTML, CSS, JavaScript, SEO, and PWA assets for ani-web.
package web

import (
	"embed"
	"io/fs"
)

// FS contains the compiled-in web UI assets served by the HTTP server.
//
//go:embed index.html styles.css player.js anilist-client.js aniskip-client.js app.js pow-worker.js manifest.webmanifest sw.js robots.txt icon-192.png icon-512.png icon-maskable-192.png icon-maskable-512.png apple-touch-icon.png
var FS embed.FS

// Assets returns the embedded web UI filesystem.
func Assets() fs.FS { return FS }
