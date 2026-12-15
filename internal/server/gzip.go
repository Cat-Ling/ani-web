// SPDX-FileCopyrightText: 2026 ani-web contributors
// SPDX-License-Identifier: GPL-3.0-or-later

package server

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
)

const minGzipBytes = 512

var gzipWriterPool = sync.Pool{
	New: func() any {
		gw, _ := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
		return gw
	},
}

type gzipMode uint8

const (
	gzipModeUndecided gzipMode = iota
	gzipModeOn
	gzipModeOff
)

type gzipResponseWriter struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
	mode        gzipMode
	aborted     bool
	buf         bytes.Buffer
	gw          *gzip.Writer
}

func (w *gzipResponseWriter) WriteHeader(code int) {
	if w.wroteHeader {
		return
	}
	w.status = code
	w.wroteHeader = true
	if !w.canAttemptGzip() {
		w.mode = gzipModeOff
		w.ResponseWriter.WriteHeader(code)
	}
}

func (w *gzipResponseWriter) canAttemptGzip() bool {
	if w.status != 0 && (w.status < 200 || w.status == http.StatusNoContent || w.status == http.StatusNotModified) {
		return false
	}
	h := w.ResponseWriter.Header()
	if h.Get("Content-Encoding") != "" {
		return false
	}
	ct := strings.ToLower(h.Get("Content-Type"))
	return shouldCompressContentType(ct)
}

func shouldCompressContentType(ct string) bool {
	if ct == "" {
		return false
	}
	if strings.Contains(ct, "text/event-stream") ||
		strings.HasPrefix(ct, "video/") ||
		strings.HasPrefix(ct, "audio/") ||
		strings.HasPrefix(ct, "image/") {
		return false
	}
	return strings.Contains(ct, "text/") ||
		strings.Contains(ct, "json") ||
		strings.Contains(ct, "javascript") ||
		strings.Contains(ct, "xml") ||
		strings.Contains(ct, "svg") ||
		strings.Contains(ct, "mpegurl")
}

func (w *gzipResponseWriter) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		w.status = http.StatusOK
		w.wroteHeader = true
	}
	switch w.mode {
	case gzipModeOn:
		return w.gw.Write(p)
	case gzipModeOff:
		return w.ResponseWriter.Write(p)
	}

	if !w.canAttemptGzip() {
		w.mode = gzipModeOff
		w.ResponseWriter.WriteHeader(w.status)
		if w.buf.Len() > 0 {
			if _, err := w.ResponseWriter.Write(w.buf.Bytes()); err != nil {
				return 0, err
			}
			w.buf.Reset()
		}
		return w.ResponseWriter.Write(p)
	}

	if w.buf.Len()+len(p) < minGzipBytes {
		return w.buf.Write(p)
	}

	w.enableGzip()
	if w.buf.Len() > 0 {
		if _, err := w.gw.Write(w.buf.Bytes()); err != nil {
			return 0, err
		}
		w.buf.Reset()
	}
	return w.gw.Write(p)
}

func (w *gzipResponseWriter) enableGzip() {
	w.mode = gzipModeOn
	h := w.ResponseWriter.Header()
	h.Del("Content-Length")
	if etag := strings.TrimSpace(h.Get("ETag")); etag != "" && !strings.HasPrefix(etag, "W/") {
		h.Set("ETag", "W/"+etag)
	}
	h.Set("Content-Encoding", "gzip")
	if !hasVaryToken(h.Values("Vary"), "Accept-Encoding") {
		h.Add("Vary", "Accept-Encoding")
	}
	gw := gzipWriterPool.Get().(*gzip.Writer)
	gw.Reset(w.ResponseWriter)
	w.gw = gw
	w.ResponseWriter.WriteHeader(w.status)
}

func hasVaryToken(values []string, token string) bool {
	for _, v := range values {
		for _, part := range strings.Split(v, ",") {
			p := strings.TrimSpace(part)
			if strings.EqualFold(p, token) || p == "*" {
				return true
			}
		}
	}
	return false
}

func (w *gzipResponseWriter) Flush() {
	if w.mode == gzipModeUndecided {
		w.mode = gzipModeOff
		if !w.wroteHeader {
			w.status = http.StatusOK
			w.wroteHeader = true
		}
		w.ResponseWriter.WriteHeader(w.status)
		if w.buf.Len() > 0 {
			_, _ = w.ResponseWriter.Write(w.buf.Bytes())
			w.buf.Reset()
		}
	} else if w.mode == gzipModeOn && w.gw != nil {
		_ = w.gw.Flush()
	}
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *gzipResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *gzipResponseWriter) finish() {
	if w.mode == gzipModeOn && w.gw != nil {
		if !w.aborted {
			_ = w.gw.Close()
		}
		w.gw.Reset(io.Discard)
		gzipWriterPool.Put(w.gw)
		w.gw = nil
		return
	}
	if w.aborted {
		w.buf.Reset()
		return
	}
	if w.mode == gzipModeUndecided {
		if w.wroteHeader {
			w.ResponseWriter.WriteHeader(w.status)
		}
		if w.buf.Len() > 0 {
			_, _ = w.ResponseWriter.Write(w.buf.Bytes())
			w.buf.Reset()
		}
	}
}

func gzipMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := path.Clean("/" + strings.TrimPrefix(r.URL.Path, "/"))
		if r.Method == http.MethodHead ||
			p == "/api/sync/events" ||
			strings.HasPrefix(p, "/api/proxy/stream") ||
			!acceptsGzip(r) {
			next.ServeHTTP(w, r)
			return
		}
		gw := &gzipResponseWriter{ResponseWriter: w}
		defer func() {
			if rec := recover(); rec != nil {
				gw.aborted = true
				gw.finish()
				panic(rec)
			}
			gw.finish()
		}()
		next.ServeHTTP(gw, r)
	})
}

func acceptsGzip(r *http.Request) bool {
	ae := strings.ToLower(r.Header.Get("Accept-Encoding"))
	for _, item := range strings.Split(ae, ",") {
		parts := strings.Split(strings.TrimSpace(item), ";")
		if len(parts) == 0 {
			continue
		}
		if strings.TrimSpace(parts[0]) != "gzip" {
			continue
		}
		q := 1.0
		for _, param := range parts[1:] {
			k, v, ok := strings.Cut(strings.TrimSpace(param), "=")
			if ok && strings.TrimSpace(k) == "q" {
				if parsed, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil {
					q = parsed
				}
			}
		}
		return q > 0
	}
	return false
}
