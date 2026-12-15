// Package webui 嵌入前端构建产物（web/dist），随二进制发布。
package webui

import (
	"bytes"
	"cnb.cool/hanyuxin/panel/internal/httpenc"
	"embed"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

//go:embed all:web/dist
var dist embed.FS

// FS 返回以 web/dist 为根的前端文件系统。
func FS() fs.FS {
	sub, err := fs.Sub(dist, "web/dist")
	if err != nil {
		panic(err)
	}
	return sub
}

// ServeIndex 始终回退到同一入口，避免浏览器缓存旧资源引用。
func ServeIndex(w http.ResponseWriter, r *http.Request, fsys fs.FS) {
	w.Header().Set("Cache-Control", "no-store")
	serveAsset(w, r, fsys, "index.html")
}

func ServeStatic(w http.ResponseWriter, r *http.Request, fsys fs.FS) {
	p := strings.TrimPrefix(r.URL.Path, "/")
	if p == "index.html" {
		ServeIndex(w, r, fsys)
		return
	}
	if strings.HasPrefix(p, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	serveAsset(w, r, fsys, p)
}

// embed.FS 的文件支持 Seek，直接读取压缩文件，避免每次请求复制整个资源。
func serveAsset(w http.ResponseWriter, r *http.Request, fsys fs.FS, p string) {
	httpenc.Vary(w.Header())
	for _, enc := range httpenc.Preferred(r.Header, "br", "gzip", "identity") {
		file := p
		switch enc {
		case "br":
			file += ".br"
		case "gzip":
			file += ".gz"
		}
		f, err := fsys.Open(file)
		if err != nil {
			if enc != "identity" {
				continue
			}
			if p == "index.html" {
				http.Error(w, "前端未构建：请先执行 make build-web", http.StatusInternalServerError)
			} else {
				http.NotFound(w, r)
			}
			return
		}
		defer f.Close()
		reader, ok := f.(io.ReadSeeker)
		if !ok {
			data, err := io.ReadAll(f)
			if err != nil {
				http.Error(w, "读取资源失败", 500)
				return
			}
			reader = bytes.NewReader(data)
		}
		if enc != "identity" {
			w.Header().Set("Content-Encoding", enc)
		}
		if p == "index.html" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
		}
		http.ServeContent(w, r, path.Base(p), time.Time{}, reader)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Error(w, "no acceptable encoding", http.StatusNotAcceptable)
}
