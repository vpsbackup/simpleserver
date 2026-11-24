package main

import (
	"bytes"
	"html"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"
)

// staticNoDirFS serves static files from a http.FileSystem. The stock
// http.FileServer generates a browsable listing for any directory without an
// index.html, which would expose everything under the static root to anonymous
// visitors, so directory listings are opt-in per mount via autoindex.
//
// Behaviour:
//   - "/" and any directory containing an index.html are served normally;
//   - a directory request without an index.html returns 404, or a generated
//     listing when autoindex is set (the upload dir; never the site root);
//   - regular file requests pass through untouched.
//
// The wrapped handler is normally mounted with http.StripPrefix, so the request
// path still carries the mount prefix while fs paths do not: prefix names that
// mount ("/pass/", empty for a root mount) and the index lookup happens below it.
//
// Note: index files are served with http.ServeContent rather than the
// wrapped FileServer, because the FileServer redirects /index.html back to
// "./" which would loop with the rewrite below.
type staticNoDirFS struct {
	handler   http.Handler // the wrapped http.FileServer
	fs        http.FileSystem
	prefix    string // URL prefix of the mount, e.g. "/pass/"; "" when mounted at /
	autoindex bool   // render a directory listing instead of 404 when there is no index.html
}

func (s staticNoDirFS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !strings.HasSuffix(r.URL.Path, "/") {
		s.handler.ServeHTTP(w, r)
		return
	}
	// directory request: serve index.html when it exists; otherwise 404, or a
	// listing on an autoindex mount (never let the FileServer list by itself).
	rel := strings.TrimPrefix(r.URL.Path, s.prefix)
	if !strings.HasPrefix(rel, "/") {
		rel = "/" + rel
	}
	rel = path.Clean(rel)
	idx := path.Join(rel, "index.html")
	f, err := s.fs.Open(idx)
	if err != nil {
		if s.autoindex {
			s.serveListing(w, r, rel)
			return
		}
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

const listingCSS = `html,body{margin:0;padding:0;background:#f1f3f5;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,"Helvetica Neue",Arial,"PingFang SC","Microsoft YaHei",sans-serif}
.wrap{max-width:760px;margin:0 auto;padding:12px 0 40px}
.head{display:flex;align-items:center;justify-content:space-between;padding:0 12px 8px}
.head h1{font-size:1.4rem;margin:0;word-break:break-all}
.head a{font-size:.85rem;color:#495057;text-decoration:none;border:1px solid #ced4da;border-radius:6px;padding:4px 10px;background:#fff}
.head a:hover{background:#e9ecef}
.meta{padding:0 12px 8px;color:#868e96;font-size:.85rem}
.list{list-style:none;margin:0;padding:0 12px}
.list li{display:flex;align-items:baseline;gap:10px;background:#fff;border-radius:8px;box-shadow:0 1px 6px rgba(0,0,0,.08);padding:9px 12px;margin-bottom:6px}
.list a{flex:1 1 auto;min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;color:#212529;text-decoration:none;font-size:.95rem}
.list a:hover{color:#dc3545;text-decoration:underline}
.list .sz{flex:0 0 auto;color:#868e96;font-size:.75rem;font-variant-numeric:tabular-nums}
.list .mt{flex:0 0 auto;color:#adb5bd;font-size:.75rem;font-variant-numeric:tabular-nums}
.empty{padding:24px 12px;color:#868e96}`

// serveListing renders a self-contained directory index for an autoindex mount.
// Links are relative to the request path, so the mount prefix needs no special
// handling here: a page at /dl/foo/ links siblings by bare name.
func (s staticNoDirFS) serveListing(w http.ResponseWriter, r *http.Request, dir string) {
	df, err := s.fs.Open(dir)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer df.Close()
	ents, err := df.Readdir(-1)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	// directories first, then case-insensitive name order — same shape the
	// hand-written gallery pages use.
	sort.Slice(ents, func(i, j int) bool {
		if ents[i].IsDir() != ents[j].IsDir() {
			return ents[i].IsDir()
		}
		return strings.ToLower(ents[i].Name()) < strings.ToLower(ents[j].Name())
	})

	// title comes from the request path, which still carries the mount prefix,
	// so the page names the directory as the visitor sees it (/dl/foo).
	title := strings.Trim(r.URL.Path, "/")
	if title == "" {
		title = "/"
	}
	esc := html.EscapeString(title)
	heading := esc
	if title != "/" {
		heading += "/"
	}

	var b bytes.Buffer
	b.WriteString("<!doctype html>\n<html lang=\"zh-cmn-Hans\">\n<head>\n")
	b.WriteString("<meta charset=\"utf-8\">\n<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	b.WriteString("<title>" + esc + "</title>\n<style>\n" + listingCSS + "\n</style>\n</head>\n<body>\n<div class=\"wrap\">\n")
	b.WriteString("<div class=\"head\"><h1>" + heading + "</h1>")
	if dir != "/" {
		b.WriteString("<a href=\"../\">&laquo; back</a>")
	}
	b.WriteString("</div>\n")
	b.WriteString("<div class=\"meta\">共 " + strconv.Itoa(len(ents)) + " 项</div>\n")
	if len(ents) == 0 {
		b.WriteString("<div class=\"empty\">空目录</div>\n")
	} else {
		b.WriteString("<ul class=\"list\">\n")
		for _, e := range ents {
			name := e.Name()
			href := url.PathEscape(name)
			size := humanSize(e.Size())
			if e.IsDir() {
				href += "/"
				name += "/"
				size = "-"
			}
			b.WriteString("<li><a href=\"" + href + "\">" + html.EscapeString(name) + "</a><span class=\"sz\">" +
				size + "</span><span class=\"mt\">" + e.ModTime().Format("2006-01-02 15:04") + "</span></li>\n")
		}
		b.WriteString("</ul>\n")
	}
	b.WriteString("</div>\n</body>\n</html>\n")

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Content-Length", strconv.Itoa(b.Len()))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write(b.Bytes())
	}
}

func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return strconv.FormatInt(n, 10) + " B"
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return strconv.FormatFloat(float64(n)/float64(div), 'f', 1, 64) + " " + string("KMGTPE"[exp]) + "iB"
}
