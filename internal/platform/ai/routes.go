package ai

import (
	_ "embed"
	"regexp"
	"strings"
)

//go:embed routes.txt
var embeddedOperations string

// go:embed preserves checkout line endings. Normalize before building the
// method/path index, including for Windows builds from a source archive.
func normalizeOperations(raw string) string {
	return strings.TrimSpace(strings.ReplaceAll(raw, "\r\n", "\n"))
}

var operations = normalizeOperations(embeddedOperations)

var segment = regexp.MustCompile(`^[A-Za-z0-9_.:-]+$`)
var routes = func() map[string][][]string {
	r := make(map[string][][]string)
	for _, line := range strings.Split(operations, "\n") {
		p := strings.Split(line, "/")
		k := p[0] + p[1]
		r[k] = append(r[k], p[2:])
	}
	return r
}()

// Match only documented methods and single, unescaped resource identifiers.
func Supported(method, path string) bool {
	if !strings.HasPrefix(path, "/") {
		return false
	}
	p := strings.Split(path[1:], "/")
	for _, s := range p {
		if !segment.MatchString(s) || s == "." || s == ".." {
			return false
		}
	}
next:
	for _, pattern := range routes[method+" "+p[0]] {
		if len(pattern) != len(p)-1 {
			continue
		}
		for i, s := range pattern {
			if s[0] != '{' && s != p[i+1] {
				continue next
			}
		}
		return true
	}
	return false
}

func Allowed(scope, method, path string) bool {
	if !Supported(method, path) {
		return false
	}
	if scope == "management" {
		return true
	}
	switch strings.Split(path, "/")[1] {
	case "organization", "projects", "vaults", "webhook_endpoints", "webhook_event_types", "safety":
		return false
	}
	if strings.HasPrefix(path, "/fine_tuning/checkpoints/") {
		return false
	}
	if scope == "project" {
		return true
	}
	if method == "GET" {
		return strings.HasPrefix(path, "/models/") || path == "/models"
	}
	if method != "POST" {
		return false
	}
	switch path {
	case "/chat/completions", "/responses", "/responses/compact", "/responses/input_tokens", "/embeddings", "/completions", "/moderations", "/audio/speech", "/audio/transcriptions", "/audio/translations", "/images/generations", "/images/edits", "/images/variations":
		return true
	}
	return false
}

func SocketPath(path string) bool {
	switch path {
	case "/realtime", "/realtime/translations", "/responses", "/live/sessions":
		return true
	}
	parts := strings.Split(path, "/")
	return len(parts) == 5 && parts[1] == "live" && parts[2] == "sessions" && segment.MatchString(parts[3]) && parts[3] != "." && parts[3] != ".." && (parts[4] == "attach" || parts[4] == "fork")
}
