// Package logging provides structured, GoReleaser-style build logs.
package logging

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// timestampLayout keeps the calendar date in front of every log line.
const timestampLayout = "20060102.15:04:05"

type Level int

const (
	Debug Level = iota
	Info
	Warn
	Error
)

type Logger struct {
	out    io.Writer
	err    io.Writer
	level  Level
	format string
	color  bool
	indent int
	mu     *sync.Mutex
}

type Event struct {
	Time    string                 `json:"time"`
	Level   string                 `json:"level"`
	Event   string                 `json:"event"`
	Message string                 `json:"message"`
	Fields  map[string]interface{} `json:"fields,omitempty"`
}

func New(out, errOut io.Writer, levelName, format string, color bool) *Logger {
	level := Info
	switch strings.ToLower(levelName) {
	case "debug":
		level = Debug
	case "warn", "warning":
		level = Warn
	case "error":
		level = Error
	}
	if format != "json" {
		format = "pretty"
	}
	if os.Getenv("NO_COLOR") != "" {
		color = false
	}
	return &Logger{out: out, err: errOut, level: level, format: format, color: color, mu: &sync.Mutex{}}
}

// WithIndent returns a logger that adds indent levels to pretty output.
// The returned logger shares configuration and locking with the receiver.
func (l *Logger) WithIndent(indent int) *Logger {
	if l == nil {
		return nil
	}
	c := *l
	c.indent = l.indent + indent
	if c.indent < 0 {
		c.indent = 0
	}
	return &c
}

func (l *Logger) Debug(event, message string, fields map[string]interface{}) {
	l.write(Debug, event, message, fields)
}
func (l *Logger) Info(event, message string, fields map[string]interface{}) {
	l.write(Info, event, message, fields)
}
func (l *Logger) Warn(event, message string, fields map[string]interface{}) {
	l.write(Warn, event, message, fields)
}
func (l *Logger) Error(event, message string, fields map[string]interface{}) {
	l.write(Error, event, message, fields)
}

// Section prints a top-level stage heading without a leading blank line.
func (l *Logger) Section(name string) { l.write(Info, "section", name, nil) }

func (l *Logger) write(level Level, event, message string, fields map[string]interface{}) {
	if l == nil || level < l.level {
		return
	}
	now := time.Now()
	w := l.out
	if level == Error {
		w = l.err
	}
	if w == nil {
		w = os.Stderr
	}
	if l.format == "json" {
		name := strings.ToLower(strings.TrimSpace(levelLabel(level)))
		b, _ := json.Marshal(Event{Time: now.Format(time.RFC3339Nano), Level: name, Event: event, Message: message, Fields: fields})
		l.mu.Lock()
		fmt.Fprintln(w, string(b))
		l.mu.Unlock()
		return
	}

	icon := "•"
	colorCode := "36"
	lineColor := ""
	switch level {
	case Debug:
		icon, colorCode = "•", "90"
	case Warn:
		colorCode = "38;5;208" // orange
		lineColor = colorCode
	case Error:
		icon, colorCode = "⨯", "31"
		lineColor = colorCode
	}
	if event == "success" {
		icon, colorCode = "✓", "32"
	}
	if event == "section" {
		colorCode = "35"
	}
	if l.color && lineColor == "" {
		icon = "\x1b[" + colorCode + "m" + icon + "\x1b[0m"
	}

	var b strings.Builder
	b.WriteString(now.Format(timestampLayout))
	b.WriteByte(' ')
	b.WriteString(strings.Repeat(" ", 2+l.indent*2))
	b.WriteString(icon)
	if event == "section" {
		b.WriteByte(' ')
		b.WriteString(message)
	} else {
		// GoReleaser style: bullet, optional scope (event), then the message.
		if event != "" && event != "success" {
			b.WriteByte(' ')
			b.WriteString(event)
		}
		if message != "" {
			b.WriteByte(' ')
			b.WriteString(message)
		}
		for _, key := range fieldKeys(fields) {
			b.WriteByte(' ')
			b.WriteString(key)
			b.WriteByte('=')
			b.WriteString(formatValue(fields[key]))
		}
	}
	line := b.String()
	if l.color && lineColor != "" {
		// Color the entire warning/error line, resetting before the newline.
		line = "\x1b[" + lineColor + "m" + line + "\x1b[0m"
	}
	line += "\n"

	l.mu.Lock()
	fmt.Fprint(w, line)
	l.mu.Unlock()
}

func levelLabel(level Level) string {
	return [...]string{"DEBUG", "INFO ", "WARN ", "ERROR"}[level]
}

// fieldKeys sorts field names alphabetically, keeping error last.
func fieldKeys(fields map[string]interface{}) []string {
	if len(fields) == 0 {
		return nil
	}
	keys := make([]string, 0, len(fields))
	for k, v := range fields {
		if v == nil {
			continue
		}
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i] == "error" {
			return false
		}
		if keys[j] == "error" {
			return true
		}
		return keys[i] < keys[j]
	})
	return keys
}

func formatValue(value interface{}) string {
	switch v := value.(type) {
	case nil:
		return ""
	case error:
		return formatValue(v.Error())
	case string:
		if v == "" || strings.ContainsAny(v, " \t\r\n\"=") {
			return strconv.Quote(v)
		}
		return v
	case time.Duration:
		return v.Round(time.Millisecond).String()
	default:
		return fmt.Sprint(v)
	}
}
