package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/heartleo/zlib/internal/config"
	"github.com/heartleo/zlib/internal/ebookmeta"
	"github.com/heartleo/zlib/internal/metasource"
	"github.com/heartleo/zlib/internal/weread"
	"github.com/heartleo/zlib/internal/zlib"
	"rsc.io/qr"
)

var taskSeq atomic.Uint64

func nextTaskID() string {
	return fmt.Sprintf("task-%d-%d", time.Now().UnixMilli(), taskSeq.Add(1))
}

func (s *DesktopService) snapshotTasks() []TransferTask {
	s.tasksMu.Lock()
	defer s.tasksMu.Unlock()
	out := make([]TransferTask, 0, len(s.taskOrder))
	for i := len(s.taskOrder) - 1; i >= 0; i-- {
		if t, ok := s.taskMap[s.taskOrder[i]]; ok {
			out = append(out, *t)
		}
	}
	return out
}

func (s *DesktopService) createTask(kind, title, authors, bookRefStr, sourcePath string) (*TransferTask, context.Context) {
	id := nextTaskID()
	ctx, cancel := context.WithCancel(context.Background())
	t := &TransferTask{
		ID:         id,
		Kind:       kind,
		BookRef:    bookRefStr,
		SourcePath: sourcePath,
		FilePath:   sourcePath,
		Title:      title,
		Authors:    authors,
		Status:     "running",
		StageText:  "准备中...",
		CreatedAt:  time.Now().UnixMilli(),
	}
	s.tasksMu.Lock()
	s.taskOrder = append(s.taskOrder, id)
	s.taskMap[id] = t
	s.taskCancels[id] = cancel
	s.tasksMu.Unlock()

	s.emit("task:update", *t)
	return t, ctx
}

func (s *DesktopService) updateTask(id string, mutate func(*TransferTask)) {
	s.tasksMu.Lock()
	t, ok := s.taskMap[id]
	if ok {
		mutate(t)
	}
	var copyTask TransferTask
	if ok {
		copyTask = *t
	}
	s.tasksMu.Unlock()
	if ok {
		s.emit("task:update", copyTask)
	}
}

func (s *DesktopService) finishTask(id, status, stageText, filePath string, err error) {
	s.tasksMu.Lock()
	if cancel, ok := s.taskCancels[id]; ok {
		delete(s.taskCancels, id)
		_ = cancel
	}
	t, ok := s.taskMap[id]
	var copyTask TransferTask
	if ok {
		t.Status = status
		t.StageText = stageText
		if filePath != "" {
			t.FilePath = filePath
		}
		if err != nil {
			t.Error = err.Error()
		}
		if status == "completed" {
			t.Percent = 100
		}
		copyTask = *t
	}
	s.tasksMu.Unlock()
	if ok {
		s.emit("task:update", copyTask)
	}
}

// CancelTask cancels an in-flight download or transfer task.
func (s *DesktopService) CancelTask(ctx context.Context, taskID string) error {
	s.tasksMu.Lock()
	cancel, ok := s.taskCancels[taskID]
	s.tasksMu.Unlock()
	if !ok {
		return errors.New("任务已结束或不存在")
	}
	cancel()
	s.finishTask(taskID, "cancelled", "已取消", "", nil)
	return nil
}

// ClearFinishedTasks removes completed/failed/cancelled items from the task list.
func (s *DesktopService) ClearFinishedTasks(ctx context.Context) []TransferTask {
	s.tasksMu.Lock()
	keptOrder := make([]string, 0, len(s.taskOrder))
	for _, id := range s.taskOrder {
		t, ok := s.taskMap[id]
		if !ok {
			continue
		}
		if t.Status == "running" || t.Status == "queued" {
			keptOrder = append(keptOrder, id)
		} else {
			delete(s.taskMap, id)
		}
	}
	s.taskOrder = keptOrder
	s.tasksMu.Unlock()
	return s.snapshotTasks()
}

func bookRef(book zlib.Book) string {
	id := strings.TrimSpace(book.ID)
	if strings.Contains(id, ":") || book.Hash == "" {
		return id
	}
	return id + ":" + book.Hash
}

// StartDownload downloads a Z-Library book and optionally chains delivery to WeRead or Kindle.
func (s *DesktopService) StartDownload(ctx context.Context, book zlib.Book, afterAction string) (TransferTask, error) {
	client, loggedIn := s.getClient()
	if !loggedIn || client == nil {
		return TransferTask{}, zlib.ErrNotLoggedIn
	}

	s.mu.RLock()
	destDir := expandHome(s.settings.DownloadDir)
	s.mu.RUnlock()
	if destDir == "" {
		destDir = defaultDownloadDir()
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return TransferTask{}, err
	}

	kind := "download"
	switch afterAction {
	case "weread":
		kind = "download_weread"
	case "kindle":
		kind = "download_kindle"
	}

	t, taskCtx := s.createTask(kind, book.Name, strings.Join(book.Authors, "、"), bookRef(book), "")
	snapshot := *t

	go func() {
		dlBook := book
		if dlBook.DownloadURL == "" {
			s.updateTask(t.ID, func(tk *TransferTask) {
				tk.StageText = "获取书籍下载链接..."
			})
			detail, err := client.FetchBookContext(taskCtx, bookRef(dlBook))
			if err != nil {
				s.finishTask(t.ID, "failed", "获取下载链接失败", "", err)
				return
			}
			dlBook = detail
		}
		if dlBook.DownloadURL == "" {
			s.finishTask(t.ID, "failed", "暂无可用下载链接", "", errors.New("书籍详情未返回下载地址"))
			return
		}

		s.updateTask(t.ID, func(tk *TransferTask) {
			tk.StageText = "正在下载电子书..."
		})
		lastEmit := time.Now()
		res, err := client.DownloadWithContext(taskCtx, dlBook.DownloadURL, destDir, func(written, total int64) {
			now := time.Now()
			if now.Sub(lastEmit) < 120*time.Millisecond && (total <= 0 || written < total) {
				return
			}
			lastEmit = now
			pct := 0.0
			if total > 0 {
				pct = float64(written) * 100 / float64(total)
			}
			s.updateTask(t.ID, func(tk *TransferTask) {
				tk.Written = written
				tk.Total = total
				tk.Percent = pct
			})
		})
		if err != nil {
			if errors.Is(err, context.Canceled) {
				s.finishTask(t.ID, "cancelled", "已取消", "", nil)
			} else {
				s.finishTask(t.ID, "failed", "下载失败", "", err)
			}
			return
		}

		embedDownloadProvenance(res.FilePath, dlBook)
		s.registerLocalCoverPath(res.FilePath)
		s.emit("quota:refresh", nil)
		s.emit("library:refresh", nil)

		switch afterAction {
		case "weread":
			s.runWeReadImport(taskCtx, t.ID, res.FilePath)
		case "kindle":
			s.runKindleSend(taskCtx, t.ID, res.FilePath)
		default:
			s.finishTask(t.ID, "completed", "下载完成", res.FilePath, nil)
		}
	}()

	return snapshot, nil
}

func embedDownloadProvenance(filePath string, book zlib.Book) {
	ref := bookRef(book)
	if !strings.Contains(ref, ":") {
		ref = ""
	}
	if book.ISBN13 == "" && book.ISBN10 == "" && book.ISBN == "" && ref == "" {
		return
	}
	cur, format, err := ebookmeta.ReadFile(filePath)
	if err != nil {
		return
	}
	_, changes := metasource.PlanDownloadISBN(cur, book.Name, book.ISBN13, book.ISBN10, book.ISBN)
	if changes == nil {
		changes = &ebookmeta.Changes{}
	}
	if ref != "" && cur.Identifier(metasource.SchemeZlibID) == "" {
		if changes.Identifiers == nil {
			changes.Identifiers = make(map[string]string)
		}
		changes.Identifiers[metasource.SchemeZlibID] = ref
	}
	ebookmeta.DropUnsupported(format, changes)
	if !changes.Empty() {
		_ = ebookmeta.WriteFile(filePath, changes)
	}
}

// StartWeReadQRLogin requests a WeChat QR login code for WeRead and polls confirmation asynchronously.
func (s *DesktopService) StartWeReadQRLogin(ctx context.Context) (WeReadQRStart, error) {
	s.CancelWeReadQRLogin(ctx)

	s.mu.RLock()
	proxyRaw := s.settings.WeReadProxyURL
	s.mu.RUnlock()

	var opts []weread.Option
	if rt := s.newHTTPTransport(proxyRaw); rt != nil {
		opts = append(opts, weread.WithTransport(rt))
	}
	wrClient := weread.NewClient(opts...)
	qrInfo, err := wrClient.RequestQRCode(ctx)
	if err != nil {
		return WeReadQRStart{}, err
	}

	code, err := qr.Encode(qrInfo.URL, qr.M)
	if err != nil {
		return WeReadQRStart{}, fmt.Errorf("生成微信读书二维码失败: %w", err)
	}
	dataURI := "data:image/png;base64," + base64.StdEncoding.EncodeToString(code.PNG())

	pollCtx, cancel := context.WithCancel(context.Background())
	s.qrMu.Lock()
	s.qrCancel = cancel
	s.qrMu.Unlock()

	go func() {
		defer cancel()
		s.emit("weread:qr", WeReadQREvent{UUID: qrInfo.UUID, State: "waiting"})

		authCode, err := wrClient.WaitForConfirmation(pollCtx, qrInfo.UUID, func() {
			s.emit("weread:qr", WeReadQREvent{UUID: qrInfo.UUID, State: "scanned"})
		})
		if err != nil {
			switch {
			case errors.Is(err, context.Canceled):
				return
			case errors.Is(err, weread.ErrQRExpired):
				s.emit("weread:qr", WeReadQREvent{UUID: qrInfo.UUID, State: "expired", Detail: "二维码已过期，请刷新重试"})
			case errors.Is(err, weread.ErrQRDeclined):
				s.emit("weread:qr", WeReadQREvent{UUID: qrInfo.UUID, State: "declined", Detail: "已在微信中取消登录"})
			default:
				s.emit("weread:qr", WeReadQREvent{UUID: qrInfo.UUID, State: "error", Detail: err.Error()})
			}
			return
		}

		creds, err := wrClient.Exchange(pollCtx, authCode)
		if err != nil {
			s.emit("weread:qr", WeReadQREvent{UUID: qrInfo.UUID, State: "error", Detail: err.Error()})
			return
		}
		if err := config.SaveWeRead(creds); err != nil {
			s.emit("weread:qr", WeReadQREvent{UUID: qrInfo.UUID, State: "error", Detail: err.Error()})
			return
		}

		authedClient, err := s.newWeReadClient()
		name := creds.Name
		if err == nil {
			if nick, nickErr := authedClient.UpdateName(pollCtx); nickErr == nil && nick != "" {
				name = nick
			}
		}
		s.emit("weread:qr", WeReadQREvent{
			UUID:  qrInfo.UUID,
			State: "confirmed",
			VID:   creds.VID,
			Name:  name,
		})
	}()

	return WeReadQRStart{
		UUID:        qrInfo.UUID,
		QRImageData: dataURI,
	}, nil
}

// CancelWeReadQRLogin aborts any active QR login polling goroutine.
func (s *DesktopService) CancelWeReadQRLogin(ctx context.Context) {
	s.qrMu.Lock()
	cancel := s.qrCancel
	s.qrCancel = nil
	s.qrMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// LogoutWeRead removes saved WeRead credentials.
func (s *DesktopService) LogoutWeRead(ctx context.Context) error {
	_, err := config.RemoveWeRead()
	return err
}

// SendFileToWeRead imports a local e-book file into the user's WeRead shelf.
func (s *DesktopService) SendFileToWeRead(ctx context.Context, filePath string) (TransferTask, error) {
	if _, err := weread.CheckImportFile(filePath); err != nil {
		return TransferTask{}, err
	}
	if _, err := config.LoadWeRead(); err != nil {
		return TransferTask{}, err
	}
	title := filepath.Base(filePath)
	t, taskCtx := s.createTask("weread", title, "微信读书导入", "", filePath)
	snapshot := *t
	go s.runWeReadImport(taskCtx, t.ID, filePath)
	return snapshot, nil
}

func (s *DesktopService) runWeReadImport(ctx context.Context, taskID, filePath string) {
	wrClient, err := s.newWeReadClient()
	if err != nil {
		s.finishTask(taskID, "failed", "微信读书未登录", filePath, err)
		return
	}

	lastEmit := time.Now()
	res, err := wrClient.ImportBook(ctx, filePath, func(p weread.ImportProgress) {
		now := time.Now()
		if p.Stage == weread.StageUpload && now.Sub(lastEmit) < 120*time.Millisecond && p.Sent < p.Total {
			return
		}
		lastEmit = now

		var stage string
		var pct float64
		switch p.Stage {
		case weread.StagePrepare:
			stage = "申请微信读书上传凭证..."
			pct = 5
		case weread.StageUpload:
			stage = "上传至微信读书..."
			if p.Total > 0 {
				pct = 10 + (float64(p.Sent)/float64(p.Total))*75
			}
		case weread.StageProcess:
			stage = fmt.Sprintf("微信读书书架解析入库 (%d/%d)...", p.Attempt, p.Attempts)
			pct = 90
		}
		s.updateTask(taskID, func(tk *TransferTask) {
			tk.StageText = stage
			tk.Written = p.Sent
			tk.Total = p.Total
			tk.Percent = pct
		})
	})
	if err != nil {
		if errors.Is(err, context.Canceled) {
			s.finishTask(taskID, "cancelled", "已取消", filePath, nil)
		} else {
			s.finishTask(taskID, "failed", "导入微信读书失败", filePath, err)
		}
		return
	}
	msg := "已导入微信读书书架"
	if res.AlreadyExisted {
		msg = "书架中已存在该书，已关联"
	}
	s.finishTask(taskID, "completed", msg, filePath, nil)
}

// SaveKindleConfig validates and persists Kindle SMTP settings.
func (s *DesktopService) SaveKindleConfig(ctx context.Context, cfg zlib.KindleConfig, password string) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	if err := config.SaveKindleConfig(cfg); err != nil {
		return err
	}
	if strings.TrimSpace(password) != "" {
		s.mu.Lock()
		next := s.settings
		next.KindlePassword = password
		if err := SaveDesktopSettings(next); err != nil {
			s.mu.Unlock()
			return err
		}
		s.settings = next
		s.mu.Unlock()
	}
	return nil
}

// SendFileToKindle sends a local e-book file to the configured Kindle email address.
func (s *DesktopService) SendFileToKindle(ctx context.Context, filePath string) (TransferTask, error) {
	cfg, err := config.LoadKindleConfig()
	if err != nil {
		return TransferTask{}, fmt.Errorf("请先配置 Kindle SMTP 信息: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return TransferTask{}, err
	}
	s.mu.RLock()
	pwd := s.settings.KindlePassword
	s.mu.RUnlock()
	if strings.TrimSpace(pwd) == "" {
		return TransferTask{}, errors.New("请先设置发件邮箱的 SMTP 授权码 / 密码")
	}

	t, taskCtx := s.createTask("kindle", filepath.Base(filePath), "推送至 "+cfg.To, "", filePath)
	snapshot := *t
	go s.runKindleSend(taskCtx, t.ID, filePath)
	return snapshot, nil
}

func (s *DesktopService) runKindleSend(ctx context.Context, taskID, filePath string) {
	cfg, err := config.LoadKindleConfig()
	if err != nil {
		s.finishTask(taskID, "failed", "Kindle 配置缺失", filePath, err)
		return
	}
	s.mu.RLock()
	pwd := s.settings.KindlePassword
	s.mu.RUnlock()
	if strings.TrimSpace(pwd) == "" {
		s.finishTask(taskID, "failed", "缺少 SMTP 授权码", filePath, errors.New("请先在传书中心填写发件邮箱 SMTP 授权码"))
		return
	}
	s.updateTask(taskID, func(tk *TransferTask) {
		tk.StageText = "正在通过 SMTP 推送至 Kindle..."
		tk.Percent = 45
	})
	if err := zlib.SendToKindleContext(ctx, filePath, cfg, pwd); err != nil {
		if errors.Is(err, context.Canceled) {
			s.finishTask(taskID, "cancelled", "已取消", filePath, nil)
		} else {
			s.finishTask(taskID, "failed", "Kindle 推送失败", filePath, err)
		}
		return
	}
	s.finishTask(taskID, "completed", "已成功推送至 Kindle", filePath, nil)
}
