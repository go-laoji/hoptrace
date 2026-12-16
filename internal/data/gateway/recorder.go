package gateway

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"hash"
	"os"
	"path/filepath"
	"sync"
	"time"

	"hoptrace/internal/biz"
)

type asciicastFactory struct{}

func NewRecorderFactory() biz.RecorderFactory {
	return &asciicastFactory{}
}

func (f *asciicastFactory) Open(baseDir, sessionID, title string, cols, rows int) (biz.SessionRecorder, error) {
	return NewAsciicastRecorder(baseDir, sessionID, title, cols, rows)
}

// AsciicastRecorder 以 asciicast v2 (.cast) 格式流式落盘终端录像，并实时计算 SHA-256 完整性哈希。
type AsciicastRecorder struct {
	path      string
	file      *os.File
	hasher    hash.Hash
	startedAt time.Time
	size      int64
	mu        sync.Mutex
	closed    bool
}

type asciicastHeader struct {
	Version   int               `json:"version"`
	Width     int               `json:"width"`
	Height    int               `json:"height"`
	Timestamp int64             `json:"timestamp"`
	Title     string            `json:"title,omitempty"`
	Env       map[string]string `json:"env,omitempty"`
}

func NewAsciicastRecorder(baseDir, sessionID, title string, cols, rows int) (*AsciicastRecorder, error) {
	now := time.Now()
	dayDir := filepath.Join(baseDir, now.Format("2006-01-02"))
	if err := os.MkdirAll(dayDir, 0o750); err != nil {
		return nil, err
	}
	path := filepath.Join(dayDir, sessionID+".cast")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o640)
	if err != nil {
		return nil, err
	}
	r := &AsciicastRecorder{
		path:      path,
		file:      f,
		hasher:    sha256.New(),
		startedAt: now,
	}
	hdr := asciicastHeader{
		Version:   2,
		Width:     cols,
		Height:    rows,
		Timestamp: now.Unix(),
		Title:     title,
		Env:       map[string]string{"TERM": "xterm-256color"},
	}
	line, err := json.Marshal(hdr)
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if err := r.writeLine(append(line, '\n')); err != nil {
		_ = f.Close()
		return nil, err
	}
	return r, nil
}

func (r *AsciicastRecorder) Path() string {
	return r.path
}

func (r *AsciicastRecorder) writeLine(b []byte) error {
	n, err := r.file.Write(b)
	if n > 0 {
		r.size += int64(n)
		_, _ = r.hasher.Write(b[:n])
	}
	return err
}

// WriteOutput 记录一帧终端输出(event type "o")。
func (r *AsciicastRecorder) WriteOutput(data []byte) error {
	if len(data) == 0 {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return nil
	}
	elapsed := time.Since(r.startedAt).Seconds()
	frame := [3]any{elapsed, "o", string(data)}
	line, err := json.Marshal(frame)
	if err != nil {
		return err
	}
	return r.writeLine(append(line, '\n'))
}

// Close 关闭录像文件并返回最终路径、字节大小与 SHA-256 哈希。
func (r *AsciicastRecorder) Close() (path string, size int64, shaHex string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return r.path, r.size, hex.EncodeToString(r.hasher.Sum(nil)), nil
	}
	r.closed = true
	err = r.file.Close()
	return r.path, r.size, hex.EncodeToString(r.hasher.Sum(nil)), err
}
