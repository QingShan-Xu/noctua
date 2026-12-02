package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/heartleo/zlib/internal/ebookmeta"
)

func encodeCoverPNG(img image.Image) ([]byte, string, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), "image/png", nil
}

// newDesktopHTTPHandler wraps the static asset handler with /api/cover, /api/local-cover,
// and (when enablePreviewRPC is true) /api/rpc/* and /api/events for browser preview mode.
func newDesktopHTTPHandler(svc *DesktopService, staticHandler http.Handler, enablePreviewRPC bool) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/api/cover", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		rawURL := strings.TrimSpace(r.URL.Query().Get("url"))
		mode := strings.TrimSpace(r.URL.Query().Get("mode"))
		if rawURL == "" {
			http.Error(w, "missing url", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()

		data, mimeType, err := svc.FetchRemoteCoverBytes(ctx, rawURL, mode)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		if mimeType == "" {
			mimeType = "image/jpeg"
		}
		w.Header().Set("Content-Type", mimeType)
		w.Header().Set("Cache-Control", "public, max-age=86400")
		_, _ = w.Write(data)
	})

	mux.HandleFunc("/api/local-cover", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		path := strings.TrimSpace(r.URL.Query().Get("path"))
		if path == "" {
			http.Error(w, "missing path", http.StatusBadRequest)
			return
		}
		abs, ok := svc.isAllowedLocalPath(path)
		if !ok {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		cover, err := ebookmeta.CoverFile(abs)
		if err != nil || cover == nil || len(cover.Data) == 0 {
			http.Error(w, "no cover", http.StatusNotFound)
			return
		}
		mt := cover.MediaType
		if mt == "" {
			mt = "image/jpeg"
		}
		w.Header().Set("Content-Type", mt)
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_, _ = w.Write(cover.Data)
	})

	mux.HandleFunc("/api/import-upload", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeRPCError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 256<<20)
		if err := r.ParseMultipartForm(64 << 20); err != nil {
			writeRPCError(w, http.StatusBadRequest, "解析拖入文件失败: "+err.Error())
			return
		}
		headers := r.MultipartForm.File["files"]
		if len(headers) == 0 {
			writeRPCError(w, http.StatusBadRequest, "未检测到文件")
			return
		}
		tmpDir, err := os.MkdirTemp("", "zlib-drop-*")
		if err != nil {
			writeRPCError(w, http.StatusInternalServerError, err.Error())
			return
		}
		defer os.RemoveAll(tmpDir)

		var savedPaths []string
		for _, fh := range headers {
			base := filepath.Base(strings.TrimSpace(fh.Filename))
			if base == "" || base == "." || base == "/" {
				continue
			}
			src, err := fh.Open()
			if err != nil {
				continue
			}
			dstPath := filepath.Join(tmpDir, base)
			dst, err := os.Create(dstPath)
			if err != nil {
				_ = src.Close()
				continue
			}
			_, copyErr := io.Copy(dst, src)
			_ = dst.Close()
			_ = src.Close()
			if copyErr == nil {
				savedPaths = append(savedPaths, dstPath)
			}
		}
		if len(savedPaths) == 0 {
			writeRPCError(w, http.StatusBadRequest, "无有效电子书文件")
			return
		}
		books, err := svc.ImportFilesToLibrary(r.Context(), savedPaths)
		if err != nil {
			writeRPCError(w, http.StatusBadRequest, err.Error())
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"result": DroppedBooksEvent{
				Count: len(savedPaths),
				Books: books,
			},
		})
	})

	if enablePreviewRPC {
		mux.HandleFunc("/api/rpc/", func(w http.ResponseWriter, r *http.Request) {
			handlePreviewRPC(svc, w, r)
		})
		mux.HandleFunc("/api/events", func(w http.ResponseWriter, r *http.Request) {
			handlePreviewSSE(svc, w, r)
		})
		mux.HandleFunc("/wails/", func(w http.ResponseWriter, r *http.Request) {
			http.NotFound(w, r)
		})
	}

	mux.Handle("/", staticHandler)
	return mux
}

func newStaticFSHandler(distFS fs.FS) http.Handler {
	sub, err := fs.Sub(distFS, "frontend/dist")
	if err != nil {
		sub = distFS
	}
	rawIndex, _ := fs.ReadFile(sub, "index.html")
	previewIndex := bytes.Replace(
		rawIndex,
		[]byte("</head>"),
		[]byte("<script>window.__ZLIB_HTTP_PREVIEW__=true;</script></head>"),
		1,
	)
	fileServer := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path == "" || path == "index.html" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write(previewIndex)
			return
		}
		if f, err := sub.Open(path); err == nil {
			_ = f.Close()
			fileServer.ServeHTTP(w, r)
			return
		}
		// SPA fallback
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(previewIndex)
	})
}

var errorInterface = reflect.TypeFor[error]()
var contextInterface = reflect.TypeFor[context.Context]()

func handlePreviewRPC(svc *DesktopService, w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	methodName := strings.TrimPrefix(r.URL.Path, "/api/rpc/")
	if methodName == "" || strings.Contains(methodName, "/") {
		writeRPCError(w, http.StatusNotFound, "unknown method")
		return
	}

	m := reflect.ValueOf(svc).MethodByName(methodName)
	if !m.IsValid() {
		writeRPCError(w, http.StatusNotFound, "method not found: "+methodName)
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil {
		writeRPCError(w, http.StatusBadRequest, err.Error())
		return
	}
	var rawArgs []json.RawMessage
	if len(bytes.TrimSpace(body)) > 0 {
		if err := json.Unmarshal(body, &rawArgs); err != nil {
			writeRPCError(w, http.StatusBadRequest, "invalid args JSON array: "+err.Error())
			return
		}
	}

	mt := m.Type()
	in := make([]reflect.Value, mt.NumIn())
	rawIdx := 0
	for i := 0; i < mt.NumIn(); i++ {
		paramType := mt.In(i)
		if i == 0 && paramType.Implements(contextInterface) {
			in[i] = reflect.ValueOf(r.Context())
			continue
		}
		argVal := reflect.New(paramType)
		if rawIdx < len(rawArgs) && len(bytes.TrimSpace(rawArgs[rawIdx])) > 0 && string(bytes.TrimSpace(rawArgs[rawIdx])) != "null" {
			if err := json.Unmarshal(rawArgs[rawIdx], argVal.Interface()); err != nil {
				writeRPCError(w, http.StatusBadRequest, fmt.Sprintf("invalid arg %d: %v", rawIdx, err))
				return
			}
		}
		in[i] = argVal.Elem()
		rawIdx++
	}

	out := m.Call(in)
	var resultVal any
	for _, v := range out {
		if v.Type().Implements(errorInterface) {
			if !v.IsNil() {
				writeRPCError(w, http.StatusBadRequest, v.Interface().(error).Error())
				return
			}
		} else {
			resultVal = v.Interface()
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"result": resultVal,
	})
}

func writeRPCError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": msg,
	})
}

func handlePreviewSSE(svc *DesktopService, w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch := svc.subscribeSSE()
	defer svc.unsubscribeSSE(ch)

	_, _ = fmt.Fprintf(w, "event: ready\ndata: {}\n\n")
	flusher.Flush()

	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
			_, _ = fmt.Fprintf(w, ": ping\n\n")
			flusher.Flush()
		case ev := <-ch:
			data, err := json.Marshal(ev.Data)
			if err != nil {
				continue
			}
			_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Name, data)
			flusher.Flush()
		}
	}
}
