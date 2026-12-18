// Package places finds folders anywhere under the home directory by name,
// ranked by how well they match and how often/recently they were visited.
package places

import (
	"bufio"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	maxDepth = 7
	maxDirs  = 200000
)

// Folders never worth descending into.
var skipNames = map[string]bool{
	"Library": true, "Applications": true, "node_modules": true, "vendor": true,
	"__pycache__": true, "venv": true, "env": true, "site-packages": true,
	"target": true, "DerivedData": true, "Pods": true, "bower_components": true,
}
var skipExts = []string{".app", ".photoslibrary", ".bundle", ".framework", ".xcodeproj", ".xcworkspace", ".musiclibrary", ".tvlibrary", ".imovielibrary"}

// Words in a request that never name a folder.
var stopwords = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`a an the my me i you we it its to into in inside on at of for from with and or
		go goto take bring open cd navigate move switch jump change enter head get back up down over
		folder folders directory directories dir dirs file files place location path
		please can could would want need show list see find search look where whats what which is are was
		that this there here then now do run make new called named all some any how many much
		let lets just also again same one first last next previous`) {
		stopwords[w] = true
	}
}

type entry struct {
	path  string
	name  string // lowercased base name
	depth int
}

type visit struct {
	count int
	last  time.Time
}

type Index struct {
	home string
	file string

	mu      sync.RWMutex
	entries []entry
	visits  map[string]*visit
	done    chan struct{} // closed when the first scan finishes
}

// New loads visit history and starts indexing home in the background.
func New(home string) *Index {
	x := &Index{
		home:   home,
		file:   filepath.Join(home, ".clai_dirs"),
		visits: map[string]*visit{},
		done:   make(chan struct{}),
	}
	x.load()
	go func() { x.scan(); close(x.done) }()
	return x
}

func (x *Index) scan() {
	var found []entry
	root := x.home
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() && p != root {
				return fs.SkipDir
			}
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		if p == root {
			return nil
		}
		name := d.Name()
		if strings.HasPrefix(name, ".") || skipNames[name] || hasSkipExt(name) || p == filepath.Join(root, "go", "pkg") {
			return fs.SkipDir
		}
		rel, _ := filepath.Rel(root, p)
		depth := strings.Count(rel, string(filepath.Separator)) + 1
		found = append(found, entry{path: p, name: strings.ToLower(name), depth: depth})
		if len(found) >= maxDirs {
			return fs.SkipAll
		}
		if depth >= maxDepth {
			return fs.SkipDir
		}
		return nil
	})
	x.mu.Lock()
	x.entries = found
	x.mu.Unlock()
}

// Visit records that the user went to dir.
func (x *Index) Visit(dir string) {
	if dir == "" || dir == x.home {
		return
	}
	x.mu.Lock()
	v := x.visits[dir]
	if v == nil {
		v = &visit{}
		x.visits[dir] = v
		if !x.indexed(dir) {
			x.entries = append(x.entries, entry{path: dir, name: strings.ToLower(filepath.Base(dir)), depth: depthOf(x.home, dir)})
		}
	}
	v.count++
	v.last = time.Now()
	x.mu.Unlock()
	x.save()
}

func (x *Index) indexed(dir string) bool {
	for _, e := range x.entries {
		if e.path == dir {
			return true
		}
	}
	return false
}

// Match returns up to limit folders whose names match words in request,
// best first. cwd itself is excluded.
func (x *Index) Match(request, cwd string, limit int) []string {
	tokens := Tokens(request)
	if len(tokens) == 0 {
		return nil
	}
	if x.done != nil {
		select { // the first scan takes well under a second; don't search half an index
		case <-x.done:
		case <-time.After(3 * time.Second):
		}
	}

	x.mu.RLock()
	defer x.mu.RUnlock()

	type scored struct {
		path  string
		score float64
	}
	var hits []scored
	seen := map[string]bool{}
	consider := func(path, name string, depth int) {
		if path == cwd || seen[path] {
			return
		}
		s := nameScore(name, tokens)
		if s == 0 {
			return
		}
		seen[path] = true
		// small bonus when parent folders also match other words
		parent := strings.ToLower(filepath.Dir(path))
		for _, t := range tokens {
			if !strings.Contains(name, t) && strings.Contains(parent, t) {
				s += 2
			}
		}
		s -= 0.3 * float64(depth)
		if v := x.visits[path]; v != nil {
			s += frecency(v)
		}
		hits = append(hits, scored{path, s})
	}
	for _, e := range x.entries {
		consider(e.path, e.name, e.depth)
	}
	for p := range x.visits {
		consider(p, strings.ToLower(filepath.Base(p)), depthOf(x.home, p))
	}

	sort.Slice(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score > hits[j].score
		}
		return hits[i].path < hits[j].path
	})
	var out []string
	for _, h := range hits {
		if _, err := os.Stat(h.path); err != nil {
			continue // moved or deleted since indexing
		}
		if nestedDuplicate(h.path, out) {
			continue
		}
		out = append(out, h.path)
		if len(out) == limit {
			break
		}
	}
	return out
}

// Tokens extracts the words of a request that could name a folder.
func Tokens(request string) []string {
	words := strings.FieldsFunc(strings.ToLower(request), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_'
	})
	var out []string
	for _, w := range words {
		w = strings.Trim(w, "-_")
		if len(w) < 2 || stopwords[w] {
			continue
		}
		out = append(out, w)
	}
	return out
}

func nameScore(name string, tokens []string) float64 {
	var s float64
	norm := normalize(name)
	for _, t := range tokens {
		nt := normalize(t)
		switch {
		case name == t || norm == nt:
			s += 10
		case strings.Contains(norm, nt) && len(nt) >= 3:
			s += 6
		case strings.HasPrefix(norm, nt) && len(nt) >= 2:
			s += 4
		}
	}
	return s
}

// normalize folds case, separators and a trailing plural "s".
func normalize(s string) string {
	s = strings.NewReplacer("-", "", "_", "", " ", "", ".", "").Replace(strings.ToLower(s))
	if len(s) > 3 && strings.HasSuffix(s, "s") {
		s = s[:len(s)-1]
	}
	return s
}

// nestedDuplicate reports whether path sits inside an already chosen folder
// of the same name (CLAI/clai under CLAI), which would only confuse the model.
func nestedDuplicate(path string, chosen []string) bool {
	name := normalize(filepath.Base(path))
	for _, c := range chosen {
		if normalize(filepath.Base(c)) == name && strings.HasPrefix(path, c+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

func frecency(v *visit) float64 {
	age := time.Since(v.last).Hours()
	recency := 3.0
	switch {
	case age > 24*30:
		recency = 0.5
	case age > 24*7:
		recency = 1
	case age > 24:
		recency = 2
	}
	return math.Min(5, math.Log2(float64(v.count)+1)*1.5) + recency
}

func depthOf(home, p string) int {
	rel, err := filepath.Rel(home, p)
	if err != nil || strings.HasPrefix(rel, "..") {
		return strings.Count(p, string(filepath.Separator))
	}
	return strings.Count(rel, string(filepath.Separator)) + 1
}

func hasSkipExt(name string) bool {
	lower := strings.ToLower(name)
	for _, e := range skipExts {
		if strings.HasSuffix(lower, e) {
			return true
		}
	}
	return false
}

// --- persistence: one "count<TAB>unix-time<TAB>path" line per folder -------

func (x *Index) load() {
	f, err := os.Open(x.file)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		parts := strings.SplitN(sc.Text(), "\t", 3)
		if len(parts) != 3 {
			continue
		}
		n, err1 := strconv.Atoi(parts[0])
		t, err2 := strconv.ParseInt(parts[1], 10, 64)
		if err1 != nil || err2 != nil {
			continue
		}
		x.visits[parts[2]] = &visit{count: n, last: time.Unix(t, 0)}
	}
}

func (x *Index) save() {
	x.mu.RLock()
	var b strings.Builder
	for p, v := range x.visits {
		fmt.Fprintf(&b, "%d\t%d\t%s\n", v.count, v.last.Unix(), p)
	}
	x.mu.RUnlock()
	tmp := x.file + ".tmp"
	if err := os.WriteFile(tmp, []byte(b.String()), 0o600); err == nil {
		_ = os.Rename(tmp, x.file)
	}
}
