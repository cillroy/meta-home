package main

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	defaultLogMaxBytes = 10 << 20
	defaultLogKeep     = 5
	metaHomeLogName    = "meta-home.log"
)

// rotatingFile writes JSON log lines to a host file and rotates by size.
// Older files are kept as name.1, name.2, ... so an upgrade can recreate the
// container without deleting the previous log history.
type rotatingFile struct {
	mu       sync.Mutex
	path     string
	maxBytes int64
	keep     int
	file     *os.File
	size     int64
}

func openRotatingLog(dir, name string, maxBytes int64, keep int) (*rotatingFile, error) {
	if strings.TrimSpace(dir) == "" {
		return nil, fmt.Errorf("log directory is empty")
	}
	if name == "" || strings.Contains(name, string(os.PathSeparator)) || name == "." || name == ".." {
		return nil, fmt.Errorf("log file name is invalid")
	}
	if maxBytes <= 0 {
		maxBytes = defaultLogMaxBytes
	}
	if keep < 1 {
		keep = defaultLogKeep
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	r := &rotatingFile{
		path:     filepath.Join(dir, name),
		maxBytes: maxBytes,
		keep:     keep,
	}
	if err := r.open(); err != nil {
		return nil, err
	}
	return r, nil
}

func (r *rotatingFile) open() error {
	file, err := os.OpenFile(r.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return err
	}
	r.file = file
	r.size = info.Size()
	return nil
}

func (r *rotatingFile) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.file == nil {
		if err := r.open(); err != nil {
			return 0, err
		}
	}
	if r.size > 0 && r.size+int64(len(p)) > r.maxBytes {
		if err := r.rotate(); err != nil {
			return 0, err
		}
	}
	n, err := r.file.Write(p)
	r.size += int64(n)
	if err == nil {
		_ = r.file.Sync()
	}
	return n, err
}

func (r *rotatingFile) rotate() error {
	if r.file != nil {
		_ = r.file.Close()
		r.file = nil
	}
	oldest := fmt.Sprintf("%s.%d", r.path, r.keep)
	_ = os.Remove(oldest)
	for i := r.keep - 1; i >= 1; i-- {
		from := fmt.Sprintf("%s.%d", r.path, i)
		to := fmt.Sprintf("%s.%d", r.path, i+1)
		if err := os.Rename(from, to); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	if err := os.Rename(r.path, r.path+".1"); err != nil && !os.IsNotExist(err) {
		return err
	}
	return r.open()
}

func (r *rotatingFile) Close() error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.file == nil {
		return nil
	}
	err := r.file.Close()
	r.file = nil
	return err
}

func configureLogger(level slog.Level, fileLogging bool) (*slog.Logger, io.Closer) {
	writers := []io.Writer{os.Stdout}
	var closer io.Closer
	dir := strings.TrimSpace(os.Getenv("META_HOME_LOG_DIR"))
	var openErr error
	if fileLogging && dir != "" {
		file, err := openRotatingLog(dir, metaHomeLogName, defaultLogMaxBytes, defaultLogKeep)
		if err != nil {
			openErr = err
		} else {
			writers = append(writers, file)
			closer = file
		}
	}
	logger := slog.New(slog.NewJSONHandler(io.MultiWriter(writers...), &slog.HandlerOptions{Level: level}))
	if openErr != nil {
		logger.Warn("file logging unavailable; continuing with stdout only", "dir", dir, "err", openErr)
	} else if closer != nil {
		logger.Info("file logging enabled", "path", filepath.Join(dir, metaHomeLogName))
	}
	return logger, closer
}
