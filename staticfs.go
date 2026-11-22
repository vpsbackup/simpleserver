package main

import (
	"io"
	"net/http"
	"path"
	"regexp"
	"strings"
)

// staticNoDirFS serves static files from a http.FileSystem but never lists
// directories. The stock http.FileServer generates a browsable listing for
// any directory without an index.html, which would expose everything under
// the static root (e.g. the upload dir /dl/) to anonymous visitors.
//
// Behaviour:
//   - "/" and any directory containing an index.html are served normally;
//   - a directory request without an index.html returns 404;
//   - regular file requests (e.g. /dl/<random>.txt) pass through untouched.
//
// The wrapped handler is normally mounted with http.StripPrefix, so the request
// path still carries the mount prefix while fs paths do not: prefix names that
// mount ("/dl/", empty for a root mount) and the index lookup happens below it.
//
// Note: index files are served with http.ServeContent rather than the
// wrapped FileServer, because the FileServer redirects /index.html back to
// "./" which would loop with the rewrite below.
type staticNoDirFS struct {
	handler http.Handler // the wrapped http.FileServer
	fs      http.FileSystem
	prefix  string // URL prefix of the mount, e.g. "/dl/"; "" when mounted at /
}

func (s staticNoDirFS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !strings.HasSuffix(r.URL.Path, "/") {
		s.handler.ServeHTTP(w, r)
		return
	}
	// directory request: only serve it when an index.html exists, otherwise
	// answer 404 instead of letting the FileServer render a listing.
	rel := strings.TrimPrefix(r.URL.Path, s.prefix)
	if !strings.HasPrefix(rel, "/") {
		rel = "/" + rel
	}
	idx := path.Join(path.Clean(rel), "index.html")
	f, err := s.fs.Open(idx)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		http.NotFound(w, r)
		return
	}
	http.ServeContent(w, r, "index.html", st.ModTime(), f)
}

// dlAttachmentHandler 决定 /dl/ 的呈现语义：能安全内联展示的类型（位图、
// 视频、音频）用 Content-Disposition: inline，点击即在浏览器里打开；
// html/svg 和一切未知类型仍强制 attachment（review #12）：上传的
// .html/.svg 只会被另存，不会在本站源里执行脚本——配合 nosniff 挡掉
// 内容嗅探，存储型 XSS 的执行面就没了。svg 能跑脚本、pdf 能内嵌 JS，
// 所以都不在 inline 名单里。
type dlAttachmentHandler struct {
	inner http.Handler
}

// inlineExtRe 匹配可在浏览器里直接渲染的扩展名。
var inlineExtRe = regexp.MustCompile(`(?i)\.(jpe?g|png|gif|webp|bmp|ico|mp4|webm|mov|avi|mkv|mp3|m4a|aac|ogg|flac|wav)$`)

func (h dlAttachmentHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if !strings.HasSuffix(r.URL.Path, "/") {
		name := strings.Map(func(c rune) rune {
			if c < 0x20 || c == '"' {
				return '_'
			}
			return c
		}, path.Base(r.URL.Path))
		disposition := "attachment"
		if inlineExtRe.MatchString(name) {
			disposition = "inline"
		}
		// 只在成功响应上挂 Content-Disposition：404/403 这类错误响应如果也带
		// attachment，浏览器不会渲染错误页，而是把它交给下载管理器并最终报
		// net::ERR_INVALID_RESPONSE——用户看到的是"站点无法访问"，而不是 404。
		// 因此把头的写入推迟到 WriteHeader 时按状态码决定。
		h.inner.ServeHTTP(&deferredDispositionWriter{
			ResponseWriter: w,
			disposition:    disposition + "; filename=\"" + name + "\"",
		}, r)
		return
	}
	h.inner.ServeHTTP(w, r)
}

// deferredDispositionWriter 在首个 2xx 响应头写出时才附加 Content-Disposition，
// 使 3xx/4xx/5xx 保持为不带 attachment 的普通响应——错误页才能被浏览器正常渲染。
type deferredDispositionWriter struct {
	http.ResponseWriter
	disposition string
	wroteHeader bool
}

func (w *deferredDispositionWriter) WriteHeader(code int) {
	if w.wroteHeader {
		return
	}
	w.wroteHeader = true
	if code >= 200 && code < 300 {
		w.ResponseWriter.Header().Set("Content-Disposition", w.disposition)
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *deferredDispositionWriter) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(p)
}

// ReadFrom 透传给底层 writer，保住大文件（视频）走 sendfile 的快路径。
func (w *deferredDispositionWriter) ReadFrom(src io.Reader) (int64, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	if rf, ok := w.ResponseWriter.(io.ReaderFrom); ok {
		return rf.ReadFrom(src)
	}
	return io.Copy(w.ResponseWriter, src)
}

// Flush 透传，Range/流式响应不受影响。
func (w *deferredDispositionWriter) Flush() {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}
