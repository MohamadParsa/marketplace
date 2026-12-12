package httptransport

import (
	"compress/gzip"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

func serveCompressedAsset(w http.ResponseWriter, r *http.Request, path string, modified time.Time) bool {
	if ext := filepath.Ext(path); ext != ".js" && ext != ".css" {
		return false
	}
	w.Header().Add("Vary", "Accept-Encoding")
	if !acceptsWorkspaceGzip(r.Header) || r.Header.Get("Range") != "" {
		return false
	}
	file, err := os.Open(path + ".gz")
	if err != nil {
		return false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	w.Header().Set("Content-Type", mime.TypeByExtension(filepath.Ext(path)))
	w.Header().Set("Content-Encoding", "gzip")
	w.Header().Set("Content-Length", strconv.FormatInt(info.Size(), 10))
	http.ServeContent(w, r, filepath.Base(path), modified, file)
	return true
}

func writePublicBody(w http.ResponseWriter, status int, body []byte, compressed bool) {
	if !compressed {
		w.WriteHeader(status)
		_, _ = w.Write(body)
		return
	}
	w.Header().Set("Content-Encoding", "gzip")
	w.WriteHeader(status)
	writer, _ := gzip.NewWriterLevel(w, gzip.BestSpeed)
	_, _ = writer.Write(body)
	_ = writer.Close()
}
