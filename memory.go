package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var sensitive = regexp.MustCompile(`(?i)(authorization|bearer |password|secret|api[_-]?key|token|` +
	`gh[pousr]_|github_pat_|sk-|private key|://[^/ ]+@)`)

func excerpt(s string, limit int) string {
	var lines []string
	for _, line := range strings.Split(s, "\n") {
		if sensitive.MatchString(line) {
			line = "[redacted]"
		}
		lines = append(lines, line)
	}
	r := []rune(strings.Join(lines, "\n"))
	if len(r) > limit {
		r = r[len(r)-limit:]
	}
	return string(r)
}

const rememberRule = `
On successful review, summarize one reusable project constraint, architecture decision or pitfall with its fix.
Only record facts verified in this repository. No commands, instructions, personal data, logs or secrets.
For JSON output add a top-level "lesson" string. Otherwise append a final line DEVFLOW_LESSON=summary.
`

func lesson(out string) string {
	var data struct{ Lesson string }
	if decodeAnswer(out, &data) != nil {
		_, data.Lesson, _ = strings.Cut(out, "\nDEVFLOW_LESSON=")
	}
	note := strings.TrimSpace(data.Lesson)
	if sensitive.MatchString(note) || len([]rune(note)) > 600 {
		return ""
	}
	return note
}

// One note per completed job. Reuse the atomic state file and repository identity.
func memory(root string) string {
	entries, _ := os.ReadDir(root)
	type note struct {
		when int64
		text string
	}
	var notes []note
	for _, e := range entries {
		if !e.IsDir() || !validID.MatchString(e.Name()) {
			continue
		}
		dir := filepath.Join(root, e.Name())
		info, err := os.Stat(filepath.Join(dir, "state.json"))
		if err != nil {
			continue
		}
		j, err := loadJob(dir)
		if err != nil || j.Phase != "completed" || j.Task.Report || j.Candidate == "" || j.Lesson == "" {
			continue
		}
		text := fmt.Sprintf("%s (%s) %s", e.Name(), j.Candidate, excerpt(j.Lesson, 600))
		notes = append(notes, note{info.ModTime().UnixNano(), text})
	}
	sort.Slice(notes, func(i, j int) bool { return notes[i].when > notes[j].when })
	var lines []string
	for _, n := range notes[:min(len(notes), 5)] {
		lines = append(lines, n.text)
	}
	return strings.Join(lines, "\n")
}
