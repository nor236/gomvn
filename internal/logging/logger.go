package logging

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"
)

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
	return &Logger{out: out, err: errOut, level: level, format: format, color: color}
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
func (l *Logger) Section(name string) { l.write(Info, "section", name, nil) }
func (l *Logger) write(level Level, event, message string, fields map[string]interface{}) {
	if level < l.level {
		return
	}
	label := []string{"DEBUG", "INFO ", "WARN ", "ERROR"}[level]
	when := time.Now().Format("15:04:05")
	w := l.out
	if level == Error {
		w = l.err
	}
	if l.format == "json" {
		name := strings.ToLower(strings.TrimSpace(label))
		b, _ := json.Marshal(Event{Time: time.Now().Format(time.RFC3339Nano), Level: name, Event: event, Message: message, Fields: fields})
		fmt.Fprintln(w, string(b))
		return
	}
	icon := map[Level]string{Debug: "·", Info: "•", Warn: "!", Error: "✗"}[level]
	if event == "success" {
		icon = "✓"
	}
	if event == "section" {
		icon = "▸"
	}
	if l.color {
		code := map[Level]string{Debug: "90", Info: "36", Warn: "33", Error: "31"}[level]
		if event == "success" {
			code = "32"
		}
		if event == "section" {
			code = "35"
		}
		icon = "\x1b[" + code + "m" + icon + "\x1b[0m"
	}
	if event == "section" {
		fmt.Fprintf(w, "\n%s %s\n", icon, strings.ToUpper(message))
		return
	}
	fmt.Fprintf(w, "%s %s %-6s %-10s %s", when, icon, label, event, message)
	if len(fields) > 0 {
		keys := make([]string, 0, len(fields))
		for k := range fields {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			fmt.Fprintf(w, "  %s=%v", k, fields[k])
		}
	}
	fmt.Fprintln(w)
}
