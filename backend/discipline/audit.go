package discipline

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// OpsEntry is one row of TIMDFT's per-day Chinese operation log.
type OpsEntry struct {
	Time    string `json:"time"`
	Tool    string `json:"tool"`
	Summary string `json:"summary"`
	Result  string `json:"result"` // ok / failed / denied
}

// OpsLog appends human-readable rows to operations-YYYYMMDD.log — the
// Chinese counterpart of the JSONL audit trail, one line per operation:
// time | tool | summary | result.
type OpsLog struct {
	mu  sync.Mutex
	Dir string
	Now func() time.Time
}

// NewOpsLog returns a log writer rooted at dir.
func NewOpsLog(dir string) *OpsLog {
	return &OpsLog{Dir: dir, Now: time.Now}
}

func (l *OpsLog) today() string {
	return l.Now().Format("20060102")
}

// Append writes one row. Failures are swallowed (audit must never break
// the operation it is auditing). O_APPEND so concurrent writers never
// truncate each other's rows.
func (l *OpsLog) Append(tool, summary, result string) {
	row := fmt.Sprintf("%s | %s | %s | %s\n",
		l.Now().Format("2006-01-02 15:04:05"), tool, summary, result)
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := os.MkdirAll(l.Dir, 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(l.Dir, "operations-"+l.today()+".log"),
		os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(row)
}

// ReadTail returns the last n lines of today's log ("" when absent).
func (l *OpsLog) ReadTail(n int) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	path := filepath.Join(l.Dir, "operations-"+l.today()+".log")
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	lines := splitLines(string(data))
	if n > 0 && len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	out := ""
	for _, ln := range lines {
		out += ln + "\n"
	}
	return out
}

func splitLines(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}
