package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// logs appends one JSON object per line to <dir>/<kind>.jsonl. Every entry
// gets a "time" field in RFC 3339 with milliseconds, so a script can match
// entries to the time window of a test.
type logs struct {
	dir string
	mu  sync.Mutex
}

func newLogs(dir string) *logs { return &logs{dir: dir} }

func (l *logs) write(kind string, entry map[string]any) {
	entry["time"] = time.Now().UTC().Format("2006-01-02T15:04:05.000Z07:00")
	line, err := json.Marshal(entry)
	if err != nil {
		log.Printf("log %s: %v", kind, err)
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	f, err := os.OpenFile(filepath.Join(l.dir, kind+".jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		log.Printf("log %s: %v", kind, err)
		return
	}
	defer f.Close()
	if _, err := f.Write(append(line, '\n')); err != nil {
		log.Printf("log %s: %v", kind, err)
	}
}
