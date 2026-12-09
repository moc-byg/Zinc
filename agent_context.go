package main

import (
	"path/filepath"
	"sort"
	"strings"
)

var agentTaskStopWords = map[string]bool{
	"a": true, "an": true, "and": true, "add": true, "change": true,
	"for": true, "from": true, "improve": true, "in": true, "into": true,
	"make": true, "of": true, "on": true, "please": true, "small": true,
	"the": true, "to": true, "update": true, "with": true,
}

func taskWords(task string) []string {
	fields := strings.Fields(strings.ToLower(task))
	words := make([]string, 0, len(fields))
	seen := make(map[string]bool)
	for _, field := range fields {
		word := strings.Trim(field, ".,:;!?'\"()[]{}<>")
		if len(word) < 3 || agentTaskStopWords[word] || seen[word] {
			continue
		}
		seen[word] = true
		words = append(words, word)
	}
	return words
}

func taskRequiresReadme(task string) bool {
	task = strings.ToLower(task)
	return strings.Contains(task, "readme") ||
		strings.Contains(task, "documentation") ||
		strings.Contains(task, "docs")
}

func diffTouchesReadme(diff string) bool {
	for _, line := range strings.Split(diff, "\n") {
		if !strings.HasPrefix(line, "diff --git ") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 4 && strings.EqualFold(filepath.Base(strings.TrimPrefix(fields[3], "b/")), "README.md") {
			return true
		}
	}
	return false
}

func prioritizeAgentFiles(paths []string, task string) []string {
	words := taskWords(task)
	readmeTask := taskRequiresReadme(task)
	type rankedPath struct {
		path  string
		score int
	}
	ranked := make([]rankedPath, 0, len(paths))
	for _, path := range paths {
		lower := strings.ToLower(filepath.ToSlash(path))
		base := strings.ToLower(filepath.Base(path))
		score := 0
		if readmeTask {
			if base == "readme.md" {
				score += 1000
			} else if strings.HasSuffix(lower, ".md") {
				score += 100
			}
		}
		for _, word := range words {
			if strings.Contains(lower, word) {
				score += 20
			}
		}
		ranked = append(ranked, rankedPath{path: path, score: score})
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].score != ranked[j].score {
			return ranked[i].score > ranked[j].score
		}
		return ranked[i].path < ranked[j].path
	})
	ordered := make([]string, len(ranked))
	for i, item := range ranked {
		ordered[i] = item.path
	}
	return ordered
}

func taskExplicitlyTargetsReadme(task string) bool {
	return strings.Contains(strings.ToLower(task), "readme")
}

// diffOnlyTouchesReadme reports whether every Git diff section targets README.md.
func diffOnlyTouchesReadme(diff string) bool {
	seen := false
	for _, line := range strings.Split(diff, "\n") {
		if !strings.HasPrefix(line, "diff --git ") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 4 {
			return false
		}
		oldPath := strings.TrimPrefix(fields[2], "a/")
		newPath := strings.TrimPrefix(fields[3], "b/")
		if !strings.EqualFold(filepath.Base(oldPath), "README.md") ||
			!strings.EqualFold(filepath.Base(newPath), "README.md") ||
			oldPath != "README.md" || newPath != "README.md" {
			return false
		}
		seen = true
	}
	return seen
}
