package logging

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Logger struct {
	mu    sync.Mutex
	std   *log.Logger
	debug bool
	file  *os.File
	dir   string
}

type record struct {
	Time   string         `json:"time"`
	Level  string         `json:"level"`
	Module string         `json:"module"`
	Msg    string         `json:"message"`
	Fields map[string]any `json:"fields,omitempty"`
}

func New(directory string, debug bool) (*Logger, error) {
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return nil, fmt.Errorf("create log dir: %w", err)
	}

	fileName := fmt.Sprintf("collector-%s.log", time.Now().Format("20060102"))
	file, err := os.OpenFile(filepath.Join(directory, fileName), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open log file: %w", err)
	}

	writer := io.MultiWriter(os.Stdout, file)
	return &Logger{
		std:   log.New(writer, "", 0),
		debug: debug,
		file:  file,
		dir:   directory,
	}, nil
}

func (l *Logger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.file == nil {
		return nil
	}
	err := l.file.Close()
	l.file = nil
	return err
}

func (l *Logger) Debug(module, msg string, kv ...any) {
	if !l.debug {
		return
	}
	l.write("debug", module, msg, kv...)
}

func (l *Logger) Info(module, msg string, kv ...any) {
	l.write("info", module, msg, kv...)
}

func (l *Logger) Warn(module, msg string, kv ...any) {
	l.write("warn", module, msg, kv...)
}

func (l *Logger) Error(module, msg string, kv ...any) {
	l.write("error", module, msg, kv...)
}

func (l *Logger) AppendNDJSON(prefix string, value any) error {
	line, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("marshal ndjson record: %w", err)
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	path := filepath.Join(l.dir, fmt.Sprintf("%s-%s.ndjson", prefix, time.Now().Format("20060102")))
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("open ndjson file %s: %w", path, err)
	}
	defer file.Close()

	if _, err := file.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("write ndjson file %s: %w", path, err)
	}
	return nil
}

func (l *Logger) write(level, module, msg string, kv ...any) {
	fields := map[string]any{}
	for i := 0; i+1 < len(kv); i += 2 {
		key, ok := kv[i].(string)
		if !ok {
			key = fmt.Sprintf("field_%d", i)
		}
		fields[key] = kv[i+1]
	}

	line, err := json.Marshal(record{
		Time:   time.Now().Format(time.RFC3339Nano),
		Level:  level,
		Module: module,
		Msg:    msg,
		Fields: fields,
	})
	if err != nil {
		line = []byte(fmt.Sprintf(`{"time":"%s","level":"error","module":"logging","message":"marshal log failed","fields":{"original_level":%q,"original_module":%q,"original_message":%q,"error":%q}}`,
			time.Now().Format(time.RFC3339Nano), level, module, msg, err.Error()))
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	l.std.Println(string(line))
}
