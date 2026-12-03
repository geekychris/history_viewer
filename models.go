package main

import (
	"regexp"
	"strings"
	"time"
)

type TargetType string

const (
	TargetSession TargetType = "session"
	TargetCommand TargetType = "command"
)

type Note struct {
	ID         string     `json:"id"`
	TargetType TargetType `json:"target_type"`
	TargetID   int        `json:"target_id"`
	Text       string     `json:"text"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

type Tag struct {
	ID         string     `json:"id"`
	TargetType TargetType `json:"target_type"`
	TargetID   int        `json:"target_id"`
	Keyword    string     `json:"keyword"` // Just a keyword/label
}

type SessionMetadata struct {
	ID         string     `json:"id"`
	TargetType TargetType `json:"target_type"`
	TargetID   int        `json:"target_id"`
	ColorCode  string     `json:"color_code,omitempty"`  // hex color like "#ff0000"
	StarRating int        `json:"star_rating,omitempty"` // 0-5 (0 means not set)
}

type CommandCategory string

const (
	CategoryVCS         CommandCategory = "version-control"
	CategoryBuild       CommandCategory = "build"
	CategoryFileOps     CommandCategory = "file-operations"
	CategoryNavigation  CommandCategory = "navigation"
	CategoryDevTools    CommandCategory = "dev-tools"
	CategorySystemAdmin CommandCategory = "system-admin"
	CategoryNetwork     CommandCategory = "network"
	CategoryContainers  CommandCategory = "containers"
	CategoryDatabase    CommandCategory = "database"
	CategoryEditor      CommandCategory = "editor"
	CategorySearch      CommandCategory = "search"
	CategoryPackage     CommandCategory = "package-manager"
	CategoryOther       CommandCategory = "other"
)

type HistoryEntry struct {
	ID          int             `json:"id"`
	Timestamp   time.Time       `json:"timestamp"`
	Duration    int             `json:"duration"`
	Command     string          `json:"command"`
	Directory   string          `json:"directory"`
	Category    CommandCategory `json:"category"`
	BaseCommand string          `json:"base_command"`
	SessionID   string          `json:"session_id"` // Changed from int to string for stable IDs
	Notes       []Note          `json:"notes,omitempty"`
	Tags        []Tag           `json:"tags,omitempty"`
}

type Session struct {
	ID             string                  `json:"id"`              // Stable hash-based ID (e.g., "sess_abc123")
	SequenceNumber int                     `json:"sequence_number"` // Display number (e.g., 5 for "Session #5")
	StartTime      time.Time               `json:"start_time"`
	EndTime        time.Time               `json:"end_time"`
	Duration       time.Duration           `json:"duration"`
	Commands       []HistoryEntry          `json:"commands"`
	Directories    []string                `json:"directories"`
	Categories     map[CommandCategory]int `json:"categories"`
	Description    string                  `json:"description"`
	Notes          []Note                  `json:"notes,omitempty"`
	Tags           []Tag                   `json:"tags,omitempty"`
	Metadata       *SessionMetadata        `json:"metadata,omitempty"` // Color and star rating
}

type CommandPattern struct {
	Command      string                  `json:"command"`
	Count        int                     `json:"count"`
	CoOccurrence map[string]int          `json:"co_occurrence"`
	Categories   map[CommandCategory]int `json:"categories"`
}

// categoryPatterns is ordered: when several patterns match, the first wins
// (e.g. "npm install" is Build, not Package).
var categoryPatterns = []struct {
	category CommandCategory
	pattern  *regexp.Regexp
}{
	{CategoryVCS, regexp.MustCompile(`^(git|hg|svn|bzr|cvs)\s`)},
	{CategoryBuild, regexp.MustCompile(`^(make|cmake|cargo|npm|yarn|pnpm|gradle|mvn|ant|bazel|go build|go test|gcc|g\+\+|clang|rustc|javac)\s`)},
	{CategoryFileOps, regexp.MustCompile(`^(cp|mv|rm|mkdir|rmdir|touch|chmod|chown|ln|cat|head|tail|less|more|dd|rsync|scp)\s`)},
	{CategoryNavigation, regexp.MustCompile(`^(cd|ls|pwd|tree|find|locate|which|whereis)\s`)},
	{CategoryDevTools, regexp.MustCompile(`^(vim|nvim|emacs|nano|code|subl|idea|pycharm|gdb|lldb|valgrind|strace|ltrace)\s`)},
	{CategorySystemAdmin, regexp.MustCompile(`^(sudo|su|systemctl|service|kill|killall|ps|top|htop|free|df|du|mount|umount|lsof|netstat|ss|iptables|ufw|systemd)\s`)},
	{CategoryNetwork, regexp.MustCompile(`^(curl|wget|ssh|scp|rsync|ping|traceroute|nslookup|dig|host|telnet|nc|netcat|ftp|sftp)\s`)},
	{CategoryContainers, regexp.MustCompile(`^(docker|podman|kubectl|k|helm|minikube|kind|k3s|nerdctl|containerd)\s`)},
	{CategoryDatabase, regexp.MustCompile(`^(psql|mysql|sqlite3|mongo|redis-cli|mongosh|clickhouse-client)\s`)},
	{CategoryEditor, regexp.MustCompile(`^(vim|nvim|emacs|nano|vi|ed|joe|pico)\s`)},
	{CategorySearch, regexp.MustCompile(`^(grep|egrep|fgrep|ag|rg|ack|find.*-name|locate)\s`)},
	{CategoryPackage, regexp.MustCompile(`^(apt|apt-get|yum|dnf|pacman|brew|pip|pip3|npm|yarn|cargo|gem|composer)\s`)},
}

// Custom category patterns (set by parser at runtime)
var customCategoryPatterns []struct {
	category CommandCategory
	pattern  *regexp.Regexp
}

// SetCustomCategoryPatterns configures custom patterns from config
func SetCustomCategoryPatterns(patterns []struct {
	Category string
	Pattern  string
}) {
	customCategoryPatterns = nil
	for _, p := range patterns {
		if compiled, err := regexp.Compile(p.Pattern); err == nil {
			customCategoryPatterns = append(customCategoryPatterns, struct {
				category CommandCategory
				pattern  *regexp.Regexp
			}{
				category: CommandCategory(p.Category),
				pattern:  compiled,
			})
		}
	}
}

func CategorizeCommand(cmd string) CommandCategory {
	cmd = strings.TrimSpace(cmd)

	// Check custom patterns first (higher priority)
	for _, custom := range customCategoryPatterns {
		if custom.pattern.MatchString(cmd) {
			return custom.category
		}
	}

	// Check built-in patterns
	for _, cp := range categoryPatterns {
		if cp.pattern.MatchString(cmd) {
			return cp.category
		}
	}
	return CategoryOther
}

func GetBaseCommand(cmd string) string {
	parts := strings.Fields(cmd)
	if len(parts) > 0 {
		return parts[0]
	}
	return cmd
}

// GetCategoryDisplayName converts a category to a friendly display name
func GetCategoryDisplayName(cat CommandCategory) string {
	// Convert dash-separated to Title Case
	parts := strings.Split(string(cat), "-")
	for i, part := range parts {
		if len(part) > 0 {
			parts[i] = strings.ToUpper(part[:1]) + part[1:]
		}
	}
	return strings.Join(parts, " ")
}

// categoryRank returns the priority of a category (its position in
// categoryPatterns); unknown categories sort after all built-in ones.
func categoryRank(cat CommandCategory) int {
	for i, cp := range categoryPatterns {
		if cp.category == cat {
			return i
		}
	}
	return len(categoryPatterns)
}
