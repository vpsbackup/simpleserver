package main

import (
	"crypto/md5"
	"errors"
	"fmt"
	dio "github.com/dilfish/tools/io"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const NeverExpire = time.Duration(time.Hour * 24 * 365)

type fileMD5Cache struct {
	Size    int64
	ModTime time.Time
	MD5     string
}

type UploaderService struct {
	MaxSize       int64
	MaxSingleFile int64
	Curr          int64
	Pending       int64
	BasePath      string
	BaseURL       string
	JumpBackURL   string
	NameLen       int
	Expire        time.Duration
	Lock          sync.Mutex
	Map           map[string]time.Time
	md5Mu         sync.Mutex
	md5Cache      map[string]fileMD5Cache
	md5WarmMu     sync.Mutex
	md5Warming    bool
}

func hashFileMD5(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := md5.New()
	if _, err := io.Copy(hash, file); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", hash.Sum(nil)), nil
}

func (u *UploaderService) cachedMD5(name string, size int64, modTime time.Time) (string, bool) {
	u.md5Mu.Lock()
	defer u.md5Mu.Unlock()
	c, ok := u.md5Cache[name]
	if !ok || c.Size != size || !c.ModTime.Equal(modTime) {
		return "", false
	}
	return c.MD5, true
}

func (u *UploaderService) putCachedMD5(name string, size int64, modTime time.Time, sum string) {
	u.md5Mu.Lock()
	u.md5Cache[name] = fileMD5Cache{Size: size, ModTime: modTime, MD5: sum}
	u.md5Mu.Unlock()
}

func (u *UploaderService) deleteCachedMD5(name string) {
	u.md5Mu.Lock()
	delete(u.md5Cache, name)
	u.md5Mu.Unlock()
}

// scheduleWarmMD5 hashes upload-dir files in the background. Coalesces overlapping runs.
func (u *UploaderService) scheduleWarmMD5() {
	u.md5WarmMu.Lock()
	if u.md5Warming {
		u.md5WarmMu.Unlock()
		return
	}
	u.md5Warming = true
	u.md5WarmMu.Unlock()
	go func() {
		defer func() {
			u.md5WarmMu.Lock()
			u.md5Warming = false
			u.md5WarmMu.Unlock()
		}()
		u.warmMD5Cache()
	}()
}

// warmMD5Cache fills md5Cache for every regular file; skips cache hits.
func (u *UploaderService) warmMD5Cache() {
	entries, err := os.ReadDir(u.BasePath)
	if err != nil {
		log.Println("warm md5 cache readdir error:", u.BasePath, err)
		return
	}
	var hashed, skipped, failed int
	start := time.Now()
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			failed++
			log.Println("warm md5 cache info error:", e.Name(), err)
			continue
		}
		if _, ok := u.cachedMD5(e.Name(), info.Size(), info.ModTime()); ok {
			skipped++
			continue
		}
		sum, err := hashFileMD5(filepath.Join(u.BasePath, e.Name()))
		if err != nil {
			failed++
			log.Println("warm md5 cache hash error:", e.Name(), err)
			continue
		}
		// 哈希期间文件可能还在写入（刚上传），这个结果对不上当前大小/mtime，丢弃，
		// 让上传路径自己写入正确的缓存，避免后完成的 warm 覆盖新值。
		if cur, statErr := os.Stat(filepath.Join(u.BasePath, e.Name())); statErr != nil ||
			cur.Size() != info.Size() || !cur.ModTime().Equal(info.ModTime()) {
			skipped++
			continue
		}
		u.putCachedMD5(e.Name(), info.Size(), info.ModTime(), sum)
		hashed++
	}
	log.Println("warm md5 cache done:", "hashed", hashed, "skipped", skipped, "failed", failed, "took", time.Since(start))
}

// WriteFile write reader into file
// quota accounting (#2): Curr is committed usage, Pending is reserved-but-
// not-yet-written bytes; effective usage is Curr+Pending. Reserve / commit /
// release all run under u.Lock, so concurrent uploads cannot race the quota
// check and the add apart, and a stalled client never holds the lock hostage.
func (u *UploaderService) reserveUpTo(want int64) int64 {
	u.Lock.Lock()
	defer u.Lock.Unlock()
	can := u.MaxSize - u.Curr - u.Pending
	if can <= 0 {
		return 0
	}
	if want > can {
		want = can
	}
	u.Pending += want
	return want
}

func (u *UploaderService) settleQuota(committed, released int64) {
	u.Lock.Lock()
	u.Curr += committed
	u.Pending -= committed + released
	if u.Pending < 0 {
		u.Pending = 0
	}
	u.Lock.Unlock()
}

func (u *UploaderService) releaseQuota(n int64) {
	u.Lock.Lock()
	u.Pending -= n
	if u.Pending < 0 {
		u.Pending = 0
	}
	u.Lock.Unlock()
}

const uploadChunkBytes int64 = 64 << 10

var (
	errUploadQuota        = errors.New("upload quota exceeded")
	errUploadTooLarge     = errors.New("file exceeds max_single_file_mb")
	errUploadBadMultipart = errors.New("bad upload request")
	errUploadNoFilePart   = errors.New("no file part")
)

// WriteFile stream rc into a new file under BasePath.
// Bytes are written chunk by chunk, each chunk's quota reserved under u.Lock
// before the read (#2), and MaxSingleFile (bytes, <=0 = unlimited) caps one
// file (#3). Any failure removes the file, drops the Map entry and rolls the
// accounting back (#4); a failed upload never registers into quota.
func (u *UploaderService) WriteFile(name string, rc io.Reader) (int64, string, error) {
	ext := filepath.Ext(name)
	if ext == "" {
		ext = ".noext"
	}
	name = dio.RandStr(u.NameLen) + ext
	fn := filepath.Join(u.BasePath, name)
	file, err := os.Create(fn)
	if err != nil {
		log.Println("create file name", err, "name", name)
		return 0, name, err
	}
	defer file.Close()
	u.Lock.Lock()
	u.Map[fn] = time.Now().Add(u.Expire)
	u.Lock.Unlock()

	hash := md5.New()
	buf := make([]byte, uploadChunkBytes)
	var written int64
	var charged int64
	var werr error
	for {
		// per-file cap (#3): at the cap, one more input byte decides
		// "exactly at cap" versus "oversize", so cap-sized files stay legal.
		if u.MaxSingleFile > 0 && written >= u.MaxSingleFile {
			if got := u.reserveUpTo(1); got == 0 {
				werr = errUploadQuota
			} else {
				var probe [1]byte
				nr, rerr := io.ReadFull(rc, probe[:])
				u.releaseQuota(got)
				if !(nr == 0 && (rerr == io.EOF || rerr == io.ErrUnexpectedEOF)) {
					werr = errUploadTooLarge
				}
			}
			break
		}
		want := uploadChunkBytes
		if u.MaxSingleFile > 0 && u.MaxSingleFile-written < want {
			want = u.MaxSingleFile - written
		}
		got := u.reserveUpTo(want)
		if got <= 0 {
			// no quota left: only a clean end-of-input is still a success
			var probe [1]byte
			nr, rerr := io.ReadFull(rc, probe[:1])
			if !(nr == 0 && (rerr == io.EOF || rerr == io.ErrUnexpectedEOF)) {
				werr = errUploadQuota
			}
			break
		}
		nr, rerr := io.ReadFull(rc, buf[:got])
		if nr > 0 {
			if _, w2 := file.Write(buf[:nr]); w2 != nil {
				u.settleQuota(0, got)
				werr = w2
				break
			}
			hash.Write(buf[:nr])
			written += int64(nr)
			charged += int64(nr)
			u.settleQuota(int64(nr), got-int64(nr))
		} else {
			u.releaseQuota(got)
		}
		if werr != nil {
			break
		}
		if rerr == io.EOF || rerr == io.ErrUnexpectedEOF {
			break
		}
		if rerr != nil {
			werr = rerr
			break
		}
	}

	if werr != nil {
		os.Remove(fn)
		u.Lock.Lock()
		delete(u.Map, fn)
		u.Curr -= charged
		if u.Curr < 0 {
			u.Curr = 0
		}
		u.Lock.Unlock()
		log.Println("upload write error", "name", name, "written", written, "error", werr)
		return written, name, werr
	}
	if info, statErr := file.Stat(); statErr == nil {
		u.putCachedMD5(name, info.Size(), info.ModTime(), fmt.Sprintf("%x", hash.Sum(nil)))
	} else {
		log.Println("stat uploaded file for md5 cache error:", name, statErr)
	}
	// Re-scan in background so any other uncached files are filled without blocking.
	u.scheduleWarmMD5()
	return written, name, nil
}

// UploadedFileInfo is one entry of the upload dir for the manager API.
type UploadedFileInfo struct {
	Name    string    `json:"name"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"modtime"`
	URL     string    `json:"url"`
	MD5     string    `json:"md5"`
	// IsDir marks a subdirectory entry. Directory rows have no MD5 and do not
	// count toward total_size; their URL ends with "/".
	IsDir bool `json:"is_dir"`
}

// ListFiles read the top level of the upload dir from disk, newest first.
// Subdirectories are listed as rows (one level only, no recursion) so the
// manager can show them; only regular files contribute to total_size.
// MD5 comes only from the in-memory cache (filled at startup / after upload in background);
// a cache miss returns an empty md5 and schedules a background warm instead of blocking.
func (u *UploaderService) ListFiles() ([]UploadedFileInfo, int64, error) {
	entries, err := os.ReadDir(u.BasePath)
	if err != nil {
		return nil, 0, err
	}
	out := make([]UploadedFileInfo, 0, len(entries))
	var total int64
	var needWarm bool
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			log.Println("file info error:", e.Name(), err)
			continue
		}
		if e.IsDir() {
			out = append(out, UploadedFileInfo{
				Name:    e.Name(),
				ModTime: info.ModTime(),
				URL:     u.BaseURL + e.Name() + "/",
				IsDir:   true,
			})
			continue
		}
		sum, ok := u.cachedMD5(e.Name(), info.Size(), info.ModTime())
		if !ok {
			needWarm = true
			sum = ""
		}
		total += info.Size()
		out = append(out, UploadedFileInfo{
			Name:    e.Name(),
			Size:    info.Size(),
			ModTime: info.ModTime(),
			URL:     u.BaseURL + e.Name(),
			MD5:     sum,
		})
	}
	if needWarm {
		u.scheduleWarmMD5()
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ModTime.After(out[j].ModTime) })
	return out, total, nil
}

// DeleteFile remove one uploaded file from disk and quota tracking.
func (u *UploaderService) DeleteFile(name string) error {
	if name == "" || name == "." || name == ".." ||
		filepath.Base(name) != name || strings.ContainsAny(name, "/\\") {
		return errors.New("bad file name")
	}
	fn := filepath.Join(u.BasePath, name)
	info, err := os.Stat(fn)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return errors.New("not a regular file")
	}
	if err := os.Remove(fn); err != nil {
		return err
	}
	u.Lock.Lock()
	delete(u.Map, fn)
	u.Curr -= info.Size()
	if u.Curr < 0 {
		u.Curr = 0
	}
	u.Lock.Unlock()
	u.deleteCachedMD5(name)
	return nil
}

// writeMultipartFile streams the first "file" part of a multipart request into
// the quota-accounted WriteFile and drains every other part, so the request
// body is always consumed. Shared by /upload and /api/files/upload so the
// quota, per-file cap and failure cleanup only exist once.
//
// MultipartReader avoids ParseMultipartForm's memory threshold and the /tmp
// spill of oversized parts (#3); any failure mid-stream removes the partial
// file and rolls the accounting back (#4).
//
// A part read error after a file was already stored is not a failure: the
// upload is complete and only the trailing bytes of the request are missing.
// /upload has always answered that case with success, and this keeps it.
func (u *UploaderService) writeMultipartFile(r *http.Request) (int64, string, error) {
	mr, err := r.MultipartReader()
	if err != nil {
		log.Println("parse upload body error:", err)
		return 0, "", errUploadBadMultipart
	}
	var uploaded int64
	var savedName string
	for {
		part, perr := mr.NextPart()
		if perr == io.EOF {
			break
		}
		if perr != nil {
			if savedName == "" {
				log.Println("read upload part error:", perr)
				return 0, "", errUploadBadMultipart
			}
			break
		}
		if part.FormName() == "file" && part.FileName() != "" && savedName == "" {
			n, name, werr := u.WriteFile(part.FileName(), part)
			part.Close()
			if werr != nil {
				log.Println("write file", werr)
				return 0, "", werr
			}
			uploaded, savedName = n, name
			continue
		}
		part.Close() // drain every other part so the request body is consumed
	}
	if savedName == "" {
		return 0, "", errUploadNoFilePart
	}
	return uploaded, savedName, nil
}

// uploadErrorToHTTP maps a writeMultipartFile error onto the upload responses
// that /upload has always returned, text and status included.
func uploadErrorToHTTP(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errUploadQuota):
		// fixed text: do not echo internal counters or paths (#6)
		http.Error(w, "upload quota exceeded", http.StatusRequestEntityTooLarge)
	case errors.Is(err, errUploadTooLarge):
		http.Error(w, "file exceeds per-file size limit", http.StatusRequestEntityTooLarge)
	case errors.Is(err, errUploadBadMultipart):
		http.Error(w, "bad upload request", http.StatusBadRequest)
	case errors.Is(err, errUploadNoFilePart):
		http.Error(w, "no file part", http.StatusBadRequest)
	default:
		http.Error(w, "upload failed", http.StatusInternalServerError)
	}
}

// Handler answers POST with the success page (curl gets the bare URL instead)
// and rejects every other method.
func (u *UploaderService) Handler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Not Supported", http.StatusMethodNotAllowed)
		return
	}
	_, savedName, err := u.writeMultipartFile(r)
	if err != nil {
		uploadErrorToHTTP(w, err)
		return
	}
	show := `<!doctype html>
<html lang="zh-cmn-Hans">
  <head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
    <title>上传成功</title>
    <style>
      body { margin: 0; min-height: 100dvh; background: #fafaf9; color: #1c1917;
        font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif;
        display: grid; place-items: center; }
      .card { background: #fff; border: 1px solid #e7e5e4; border-radius: 16px; padding: 24px;
        max-width: 560px; width: calc(100% - 32px); box-shadow: 0 1px 2px rgba(0,0,0,0.04); }
      h1 { margin: 0 0 12px; font-size: 20px; }
      p { margin: 8px 0; font-size: 14px; line-height: 1.7; word-break: break-all; }
      a { color: #2563eb; }
    </style>
  </head>
  <body>
    <div class="card">
      <h1>上传成功 ✔</h1>
      <p>文件访问地址：<a href="` + u.BaseURL + savedName + `">` + u.BaseURL + savedName + `</a></p>`

	if u.JumpBackURL != "" {
		show = show + `      <p>或者返回<a href="` + u.JumpBackURL + `">上传页面</a>继续。</p>`
	}
	show = show + `    </div>
  </body>
</html>`

	if IsCurl(r) {
		io.WriteString(w, u.BaseURL+savedName+"\n")
	} else {
		io.WriteString(w, show)
	}
}

// NewUploadService builds the upload service. maxSize is the per-file cap in
// bytes (was ParseMultipartForm's memory threshold, see #3/#18); maxTotal is
// the total quota in bytes, accounted with in-flight reservations included.
func NewUploadService(baseURL, basePath, jump string, maxSize, maxTotal int64, expire time.Duration, nameLen int) *UploaderService {
	var u UploaderService
	u.MaxSize = maxTotal
	u.MaxSingleFile = maxSize
	u.BasePath = basePath
	u.BaseURL = baseURL
	u.JumpBackURL = jump
	u.NameLen = nameLen
	if expire < time.Minute {
		expire = time.Minute
	}
	u.Expire = expire
	if expire != NeverExpire {
		log.Println("u.Expire", "expire", expire)
	}
	if u.NameLen < 1 {
		u.NameLen = 10
	}
	u.Map = make(map[string]time.Time)
	u.md5Cache = make(map[string]fileMD5Cache)
	if expire != NeverExpire {
		go u.Patrol()
	}
	u.scheduleWarmMD5()
	return &u
}

func (u *UploaderService) Patrol() {
	for {
		time.Sleep(time.Minute)
		tbd := []string{}
		u.Lock.Lock()
		for k, v := range u.Map {
			if v.Before(time.Now()) {
				tbd = append(tbd, k)
			}
		}
		u.Lock.Unlock()
		for _, tb := range tbd {
			if info, err := os.Stat(tb); err == nil {
				u.Lock.Lock()
				u.Curr -= info.Size()
				if u.Curr < 0 {
					u.Curr = 0
				}
				u.Lock.Unlock()
			}
			os.Remove(tb)
			log.Println("uploader service remove", "file name", tb)
			u.Lock.Lock()
			delete(u.Map, tb)
			u.Lock.Unlock()
			u.deleteCachedMD5(filepath.Base(tb))
		}
	}
}

func GetUploadPage(title, path string) string {
	var page = `<!doctype html>
<html lang="zh-cmn-Hans">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1, viewport-fit=cover">
  <meta name="theme-color" content="#fafaf9">
  <title>` + title + `</title>
  <style>
    :root {
      --bg: #fafaf9;
      --card: #ffffff;
      --line: #e7e5e4;
      --text: #1c1917;
      --muted: #78716c;
      --accent: #2563eb;
      --accent-text: #ffffff;
      --danger: #b91c1c;
      --btn-bg: #f5f5f4;
      --btn-line: #e7e5e4;
      --input-bg: #fafaf9;
    }
    * { box-sizing: border-box; }
    body {
      margin: 0;
      min-height: 100dvh;
      background: var(--bg);
      color: var(--text);
      font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif;
    }
    .page { max-width: 760px; margin: 0 auto; padding: max(20px, env(safe-area-inset-top)) 16px max(24px, env(safe-area-inset-bottom)); }
    .topbar { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 20px; }
    .brand { display: flex; align-items: center; gap: 10px; font-weight: 650; letter-spacing: 0.02em; }
    .brand-mark {
      width: 34px; height: 34px; border-radius: 10px; display: grid; place-items: center;
      background: var(--accent); color: var(--accent-text); font-size: 15px;
    }
    .brand-sub { display: block; font-size: 12px; color: var(--muted); font-weight: 400; }
    .btn {
      appearance: none; border: 1px solid var(--btn-line); border-radius: 10px;
      background: var(--btn-bg); color: var(--text);
      padding: 8px 14px; font-size: 14px; cursor: pointer; text-decoration: none;
      display: inline-flex; align-items: center; gap: 6px; min-height: 38px;
      transition: background .15s, border-color .15s;
    }
    .btn:hover { background: #ebebe9; }
    .btn-primary { background: var(--accent); color: var(--accent-text); border-color: var(--accent); font-weight: 600; }
    .btn-primary:hover { background: #1d4fd8; }
    .btn-primary:disabled { opacity: .5; cursor: not-allowed; }
    .btn-danger { color: var(--danger); }
    .btn-danger:hover { background: #fdecec; }
    .card {
      background: var(--card); border: 1px solid var(--line); border-radius: 16px;
      padding: 18px; box-shadow: 0 1px 2px rgba(0,0,0,0.04);
    }
    .composer { margin-bottom: 22px; }
    .file-line { display: flex; gap: 10px; align-items: center; flex-wrap: wrap; margin-bottom: 12px; }
    .file-label {
      border: 1px dashed var(--line); border-radius: 10px; background: var(--input-bg);
      color: var(--muted); padding: 10px 16px; cursor: pointer; font-size: 14px;
      display: inline-flex; align-items: center; gap: 8px; min-height: 40px;
    }
    .file-label:hover { border-color: var(--accent); color: var(--text); }
    .file-label input { display: none; }
    .file-name { color: var(--muted); font-size: 13px; word-break: break-all; flex: 1; min-width: 140px; }
    .progress { height: 6px; border-radius: 999px; background: var(--input-bg); overflow: hidden; margin-bottom: 12px; display: none; }
    .progress .bar { height: 100%; width: 0; background: var(--accent); transition: width .2s; }
    .composer-foot { display: flex; align-items: center; justify-content: space-between; gap: 12px; flex-wrap: wrap; }
    .hint { font-size: 12px; color: var(--muted); word-break: break-all; }
    .hint code { color: var(--accent); }
    .list-head {
      display: flex; align-items: center; justify-content: space-between;
      margin: 0 2px 12px; color: var(--muted); font-size: 13px;
    }
    .msg-list { display: flex; flex-direction: column; gap: 12px; }
    .file-card { padding: 14px 16px; }
    .file-top { display: flex; align-items: center; justify-content: space-between; gap: 10px; margin-bottom: 6px; font-size: 12px; color: var(--muted); flex-wrap: wrap; }
    .file-title { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 14px; word-break: break-all; margin-bottom: 12px; }
    .file-title a { color: var(--text); text-decoration: none; border-bottom: 1px dotted var(--line); }
    .file-title a:hover { color: var(--accent); }
    .file-md5 { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; user-select: all; word-break: break-all; }
    .msg-actions { display: flex; gap: 8px; flex-wrap: wrap; }
    .msg-actions .btn { padding: 6px 12px; font-size: 13px; min-height: 34px; }
    .empty { text-align: center; color: var(--muted); padding: 32px 0; font-size: 14px; }
    .empty a { color: var(--accent); }
    .toast {
      position: fixed; left: 50%; bottom: 28px; transform: translateX(-50%) translateY(20px);
      background: var(--card); border: 1px solid var(--line); color: var(--text);
      padding: 10px 18px; border-radius: 12px; font-size: 14px; opacity: 0; pointer-events: none;
      transition: opacity .2s, transform .2s; z-index: 99; max-width: 86vw;
      box-shadow: 0 8px 24px rgba(0,0,0,0.12);
    }
    .toast.show { opacity: 1; transform: translateX(-50%) translateY(0); }
    .toast.ok { border-color: rgba(37,99,235,0.45); }
    .toast.err { border-color: rgba(185,28,28,0.5); }
    @media (max-width: 480px) {
      .page { padding-left: 12px; padding-right: 12px; }
      .card { padding: 14px; border-radius: 13px; }
      .msg-actions .btn { flex: 1; justify-content: center; }
      .composer-foot { flex-direction: column; align-items: stretch; }
      .composer-foot .btn-primary { justify-content: center; }
      .file-line { flex-direction: column; align-items: stretch; }
      .file-label { justify-content: center; }
    }
  </style>
</head>
<body>
<div class="page">
  <div class="topbar">
    <div class="brand">
      <span class="brand-mark">⇪</span>
      <span>` + title + `<span class="brand-sub">单次最大 10M · 累积 10G</span></span>
    </div>
    <button class="btn" id="refresh-btn" type="button">刷新</button>
  </div>

  <form class="card composer" id="upload-form" action="` + path + `" method="post" enctype="multipart/form-data">
    <div class="file-line">
      <label class="file-label">📎 选择文件
        <input type="file" name="file" id="file-input" required>
      </label>
      <span class="file-name" id="file-name">未选择文件</span>
    </div>
    <div class="progress" id="progress"><div class="bar" id="progress-bar"></div></div>
    <div class="composer-foot">
      <span class="hint">curl 也行：curl -X POST -H "Content-Type: multipart/form-data" -F "file=@f.ext" -H "X-Site-Token: 密码" https://` + Cfg.Domain + `/upload</span>
      <button class="btn btn-primary" type="submit" id="upload-btn">上传</button>
    </div>
  </form>

  <div class="list-head">
    <span id="list-count"></span>
    <span>按时间倒序</span>
  </div>
  <div class="msg-list" id="file-list"><div class="empty">加载中…</div></div>
</div>

<div class="toast" id="toast"></div>

<script>
(function () {
  'use strict';

  var listEl = document.getElementById('file-list');
  var countEl = document.getElementById('list-count');
  var form = document.getElementById('upload-form');
  var input = document.getElementById('file-input');
  var fileNameEl = document.getElementById('file-name');
  var uploadBtn = document.getElementById('upload-btn');
  var progressEl = document.getElementById('progress');
  var barEl = document.getElementById('progress-bar');
  var toastEl = document.getElementById('toast');
  var toastTimer = null;

  function escapeHtml(s) {
    return String(s)
      .replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
      .replace(/"/g, '&quot;').replace(/'/g, '&#39;');
  }

  function toast(msg, ok) {
    toastEl.textContent = msg;
    toastEl.className = 'toast show ' + (ok ? 'ok' : 'err');
    clearTimeout(toastTimer);
    toastTimer = setTimeout(function () { toastEl.className = 'toast'; }, 2200);
  }

  function fmtTime(iso) {
    var d = new Date(iso);
    if (isNaN(d.getTime())) return iso;
    return d.toLocaleString('zh-CN', {
      timeZone: 'Asia/Shanghai', hour12: false,
      year: 'numeric', month: '2-digit', day: '2-digit',
      hour: '2-digit', minute: '2-digit', second: '2-digit'
    });
  }

  function humanSize(n) {
    if (n < 1024) return n + ' B';
    var units = ['KB', 'MB', 'GB', 'TB'];
    var i = -1;
    do { n /= 1024; i++; } while (n >= 1024 && i < units.length - 1);
    return n.toFixed(n >= 100 ? 0 : 1) + ' ' + units[i];
  }

  function errMsg(res) {
    if (res.status === 401) return '请先在 /dilfish.html 登录';
    return '请求失败 (HTTP ' + res.status + ')';
  }

  function copyText(text) {
    if (navigator.clipboard && window.isSecureContext) {
      return navigator.clipboard.writeText(text);
    }
    return new Promise(function (resolve, reject) {
      var ta = document.createElement('textarea');
      ta.value = text;
      ta.style.position = 'fixed';
      ta.style.opacity = '0';
      document.body.appendChild(ta);
      ta.select();
      try {
        document.execCommand('copy') ? resolve() : reject(new Error('copy failed'));
      } catch (e) {
        reject(e);
      } finally {
        document.body.removeChild(ta);
      }
    });
  }

  function render(files, total) {
    countEl.textContent = '共 ' + files.length + ' 项 · ' + humanSize(total);
    if (!files.length) {
      listEl.innerHTML = '<div class="empty">还没有文件，传一个吧</div>';
      return;
    }
    var html = '';
    for (var i = 0; i < files.length; i++) {
      var f = files[i];
      var name = escapeHtml(f.name);
      if (f.is_dir) {
        html += '<article class="card file-card" data-name="' + name + '">'
          + '<div class="file-top"><span>' + escapeHtml(fmtTime(f.modtime)) + '</span><span>目录</span></div>'
          + '<div class="file-title"><a href="' + escapeHtml(f.url) + '" target="_blank" rel="noopener">' + name + '/</a></div>'
          + '<div class="msg-actions">'
          + '<a class="btn" href="' + escapeHtml(f.url) + '" target="_blank" rel="noopener">打开</a>'
          + '</div></article>';
        continue;
      }
      html += '<article class="card file-card" data-name="' + name + '" data-md5="' + escapeHtml(f.md5 || '') + '">'
        + '<div class="file-top"><span>' + escapeHtml(fmtTime(f.modtime)) + '</span><span>' + humanSize(f.size) + '</span></div>'
        + '<div class="file-title"><a href="' + escapeHtml(f.url) + '" target="_blank" rel="noopener">' + name + '</a></div>'
        + '<div class="file-top"><span>MD5</span><span class="file-md5">' + escapeHtml(f.md5 || '未知') + '</span></div>'
        + '<div class="msg-actions">'
        + '<button class="btn" type="button" data-act="copy">拷贝链接</button>'
        + '<button class="btn" type="button" data-act="copy-md5">拷贝 MD5</button>'
        + '<a class="btn" href="' + escapeHtml(f.url) + '" target="_blank" rel="noopener">打开</a>'
        + '<button class="btn btn-danger" type="button" data-act="del">删除</button>'
        + '</div></article>';
    }
    listEl.innerHTML = html;
  }

  function loadList() {
    fetch('/api/files/list', { credentials: 'same-origin' })
      .then(function (res) {
        if (!res.ok) throw new Error(errMsg(res));
        var ct = res.headers.get('content-type') || '';
        if (ct.indexOf('json') === -1) throw new Error('请先在 /dilfish.html 登录');
        return res.json();
      })
      .then(function (data) { render(data.list || [], data.total_size || 0); })
      .catch(function (e) {
        countEl.textContent = '';
        listEl.innerHTML = '<div class="empty">' + escapeHtml(e.message)
          + '。<a href="/dilfish.html">去登录</a></div>';
      });
  }

  input.addEventListener('change', function () {
    fileNameEl.textContent = input.files.length ? input.files[0].name : '未选择文件';
  });

  form.addEventListener('submit', function (ev) {
    ev.preventDefault();
    if (!input.files.length) {
      toast('先选择一个文件', false);
      return;
    }
    var fd = new FormData();
    fd.append('file', input.files[0]);
    var xhr = new XMLHttpRequest();
    uploadBtn.disabled = true;
    progressEl.style.display = 'block';
    barEl.style.width = '0';
    xhr.upload.addEventListener('progress', function (ev2) {
      if (ev2.lengthComputable) {
        barEl.style.width = Math.round(ev2.loaded / ev2.total * 100) + '%';
      }
    });
    xhr.addEventListener('load', function () {
      uploadBtn.disabled = false;
      setTimeout(function () { progressEl.style.display = 'none'; }, 400);
      if (xhr.status === 200) {
        input.value = '';
        fileNameEl.textContent = '未选择文件';
        toast('上传成功', true);
        loadList();
      } else {
        toast('上传失败：' + errMsg(xhr), false);
      }
    });
    xhr.addEventListener('error', function () {
      uploadBtn.disabled = false;
      progressEl.style.display = 'none';
      toast('上传失败：网络错误', false);
    });
    xhr.open('POST', form.getAttribute('action'));
    xhr.withCredentials = true;
    xhr.send(fd);
  });

  listEl.addEventListener('click', function (ev) {
    var btn = ev.target.closest('button[data-act]');
    if (!btn) return;
    var card = btn.closest('.file-card');
    var name = card.getAttribute('data-name');

    if (btn.getAttribute('data-act') === 'copy') {
      var link = card.querySelector('.file-title a').href;
      copyText(link)
        .then(function () { toast('链接已拷贝', true); })
        .catch(function (e) { toast('拷贝失败：' + e.message, false); });
      return;
    }

    if (btn.getAttribute('data-act') === 'copy-md5') {
      var md5 = card.getAttribute('data-md5') || '';
      if (!md5) {
        toast('MD5 未知', false);
        return;
      }
      copyText(md5)
        .then(function () { toast('MD5 已拷贝', true); })
        .catch(function (e) { toast('拷贝失败：' + e.message, false); });
      return;
    }

    if (btn.getAttribute('data-act') === 'del') {
      if (!confirm('确定删除 ' + name + ' ？删除后下载链接立即失效。')) return;
      fetch('/api/files/delete', {
        method: 'POST',
        credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name: name })
      })
        .then(function (res) {
          if (!res.ok) throw new Error(errMsg(res));
          toast('已删除', true);
          loadList();
        })
        .catch(function (e) { toast('删除失败：' + e.message, false); });
    }
  });

  document.getElementById('refresh-btn').addEventListener('click', loadList);
  loadList();
})();
</script>
</body>
</html>
`
	return page
}
