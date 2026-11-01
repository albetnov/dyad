// Package pathcomplete lists filesystem candidates for a typed path. It reads
// one directory at a time, honors a default ignore set plus the nested
// .gitignore chain, and never builds a repository-wide index. Typed paths are
// always resolved literally; ignores only filter the suggestions offered.
package pathcomplete

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gobwas/glob"
)

// DefaultLimit caps the suggestions returned when the caller passes no limit.
const DefaultLimit = 50

// Suggestion is one completion candidate. Path is relative to the typed base
// for relative queries and absolute for absolute ones.
type Suggestion struct {
	Path string
	Dir  bool
}

// Result carries the offered suggestions and the total number of matches.
type Result struct {
	Suggestions []Suggestion
	Total       int
}

// Completer offers path completions under a project root.
type Completer struct {
	root string

	mu     sync.Mutex
	dirs   map[string]cachedDir
	rules  map[string]cachedRules
	order  []string
	maxDir int
}

type cachedDir struct {
	modified time.Time
	entries  []entryInfo
}

type entryInfo struct {
	name  string
	isDir bool
}

type cachedRules struct {
	modified time.Time
	rules    []rule
}

type rule struct {
	base     string
	pattern  string
	negated  bool
	dirOnly  bool
	anchored bool
	matcher  glob.Glob
}

// defaultIgnores is the name set hidden from suggestions. Naming an ignored
// segment explicitly still resolves it.
var defaultIgnores = map[string]bool{
	".git":         true,
	".hg":          true,
	".svn":         true,
	"node_modules": true,
	"vendor":       true,
	"dist":         true,
	"build":        true,
	"target":       true,
	"bin":          true,
	"obj":          true,
	"__pycache__":  true,
	".venv":        true,
	"venv":         true,
	".cache":       true,
	".next":        true,
	".turbo":       true,
	"coverage":     true,
}

// New builds a completer rooted at root. An empty root falls back to the
// process working directory.
func New(root string) *Completer {
	if strings.TrimSpace(root) == "" {
		root, _ = os.Getwd()
	}
	if absolute, err := filepath.Abs(root); err == nil {
		root = absolute
	}
	return &Completer{
		root:   filepath.Clean(root),
		dirs:   make(map[string]cachedDir),
		rules:  make(map[string]cachedRules),
		maxDir: 32,
	}
}

// Root returns the resolved project root.
func (c *Completer) Root() string {
	return c.root
}

// Suggest returns completion candidates for query. An empty query lists the
// root; a trailing separator lists the named directory. Suggestions are files
// first, then directories, each alphabetically.
func (c *Completer) Suggest(ctx context.Context, query string, limit int) (Result, error) {
	if limit <= 0 {
		limit = DefaultLimit
	}
	if c == nil {
		return Result{}, errors.New("path completion is unavailable")
	}

	query = expandHome(filepath.FromSlash(strings.TrimSpace(query)))
	dirPart, namePrefix := filepath.Split(query)

	base := c.root
	if dirPart != "" {
		if filepath.IsAbs(dirPart) {
			base = filepath.Clean(dirPart)
		} else {
			base = filepath.Clean(filepath.Join(c.root, dirPart))
		}
	}

	if err := ctx.Err(); err != nil {
		return Result{}, err
	}

	info, err := os.Stat(base)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Result{}, nil
		}
		return Result{}, fmt.Errorf("inspect %s: %w", base, err)
	}
	if !info.IsDir() {
		return Result{}, nil
	}

	entries, err := c.readDir(ctx, base)
	if err != nil {
		return Result{}, err
	}

	chain, err := c.ignoresFor(ctx, base)
	if err != nil {
		return Result{}, err
	}

	lowerPrefix := strings.ToLower(namePrefix)
	showHidden := strings.HasPrefix(namePrefix, ".")

	matches := make([]Suggestion, 0, limit)
	total := 0
	for index, entry := range entries {
		if index%64 == 0 {
			if err := ctx.Err(); err != nil {
				return Result{}, err
			}
		}
		name := entry.name
		if !strings.HasPrefix(strings.ToLower(name), lowerPrefix) {
			continue
		}
		if strings.HasPrefix(name, ".") && !showHidden {
			continue
		}
		if defaultIgnores[name] {
			continue
		}
		ignored := ignoredByRules(chain, base, c.root, name, entry.isDir)
		if ignored {
			continue
		}
		total++
		if len(matches) >= limit {
			continue
		}
		matches = append(matches, Suggestion{
			Path: joinQuery(dirPart, name),
			Dir:  entry.isDir,
		})
	}

	sort.SliceStable(matches, func(i, j int) bool {
		left, right := matches[i], matches[j]
		if left.Dir != right.Dir {
			return !left.Dir
		}
		return strings.ToLower(filepath.Base(left.Path)) < strings.ToLower(filepath.Base(right.Path))
	})

	return Result{Suggestions: matches, Total: total}, nil
}

func (c *Completer) readDir(ctx context.Context, dir string) ([]entryInfo, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("inspect %s: %w", dir, err)
	}

	c.mu.Lock()
	if cached, ok := c.dirs[dir]; ok && cached.modified.Equal(info.ModTime()) {
		entries := cached.entries
		c.mu.Unlock()
		return entries, nil
	}
	c.mu.Unlock()

	raw, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read directory %s: %w", dir, err)
	}

	entries := make([]entryInfo, 0, len(raw))
	for index, entry := range raw {
		if index%64 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			// Symlinked directories are never descended; a symlink to a regular
			// file is still a legitimate attachment source.
			target, err := os.Stat(filepath.Join(dir, entry.Name()))
			if err != nil || target.IsDir() {
				continue
			}
			entries = append(entries, entryInfo{name: entry.Name()})
			continue
		}
		entries = append(entries, entryInfo{name: entry.Name(), isDir: entry.IsDir()})
	}

	c.mu.Lock()
	if len(c.order) >= c.maxDir {
		delete(c.dirs, c.order[0])
		c.order = c.order[1:]
	}
	if _, exists := c.dirs[dir]; !exists {
		c.order = append(c.order, dir)
	}
	c.dirs[dir] = cachedDir{modified: info.ModTime(), entries: entries}
	c.mu.Unlock()

	return entries, nil
}

// ignoresFor returns the ordered rule chain that applies to candidates inside
// base.
func (c *Completer) ignoresFor(ctx context.Context, base string) ([]rule, error) {
	relative, err := filepath.Rel(c.root, base)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return nil, nil
	}

	chain := make([]rule, 0, 8)
	current := c.root
	chain = append(chain, c.rulesAt(ctx, current)...)
	if relative != "." {
		for _, segment := range strings.Split(relative, string(filepath.Separator)) {
			current = filepath.Join(current, segment)
			chain = append(chain, c.rulesAt(ctx, current)...)
		}
	}
	return chain, nil
}

func (c *Completer) rulesAt(ctx context.Context, dir string) []rule {
	path := filepath.Join(dir, ".gitignore")
	info, err := os.Stat(path)
	if err != nil {
		return nil
	}

	c.mu.Lock()
	if cached, ok := c.rules[dir]; ok && cached.modified.Equal(info.ModTime()) {
		rules := cached.rules
		c.mu.Unlock()
		return rules
	}
	c.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return nil
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return nil
	}

	rules := parseRules(content, dir)
	c.mu.Lock()
	c.rules[dir] = cachedRules{modified: info.ModTime(), rules: rules}
	c.mu.Unlock()
	return rules
}

func parseRules(content []byte, base string) []rule {
	rules := make([]rule, 0, 16)
	for _, line := range strings.Split(string(content), "\n") {
		line = strings.TrimSuffix(line, "\r")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}

		parsed := rule{base: base}
		if strings.HasPrefix(trimmed, "!") {
			parsed.negated = true
			trimmed = strings.TrimPrefix(trimmed, "!")
		}
		if strings.HasSuffix(trimmed, string(filepath.Separator)) || strings.HasSuffix(trimmed, "/") {
			parsed.dirOnly = true
			trimmed = strings.TrimRight(trimmed, "/")
		}
		if strings.HasPrefix(trimmed, "/") {
			parsed.anchored = true
			trimmed = strings.TrimPrefix(trimmed, "/")
		}
		if trimmed == "" {
			continue
		}
		compiled, err := glob.Compile(trimmed, '/')
		if err != nil {
			continue
		}
		parsed.pattern = trimmed
		parsed.matcher = compiled
		rules = append(rules, parsed)
	}
	return rules
}

func ignoredByRules(chain []rule, base, root, name string, isDir bool) bool {
	if len(chain) == 0 {
		return false
	}
	ignored := false
	for _, item := range chain {
		relative, err := filepath.Rel(item.base, base)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			continue
		}
		candidate := name
		if relative != "." {
			candidate = filepath.Join(relative, name)
		}
		candidate = filepath.ToSlash(candidate)
		if item.dirOnly && !isDir {
			continue
		}
		if matchesRule(item, candidate) {
			ignored = !item.negated
		}
	}
	return ignored
}

func matchesRule(item rule, candidate string) bool {
	if item.matcher == nil {
		return false
	}
	if item.anchored {
		return item.matcher.Match(candidate)
	}
	if !strings.Contains(item.pattern, "/") {
		for _, segment := range strings.Split(candidate, "/") {
			if item.matcher.Match(segment) {
				return true
			}
		}
		return false
	}
	segments := strings.Split(candidate, "/")
	for index := range segments {
		if item.matcher.Match(strings.Join(segments[index:], "/")) {
			return true
		}
	}
	return false
}

func joinQuery(dirPart, name string) string {
	if dirPart == "" {
		return name
	}
	return filepath.ToSlash(filepath.Join(filepath.FromSlash(dirPart), name))
}

func expandHome(query string) string {
	if query != "~" && !strings.HasPrefix(query, "~"+string(filepath.Separator)) {
		return query
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return query
	}
	if query == "~" {
		return home
	}
	return filepath.Join(home, strings.TrimPrefix(query, "~"+string(filepath.Separator)))
}
