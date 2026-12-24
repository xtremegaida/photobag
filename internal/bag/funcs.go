package bag

import (
	"bytes"
	"database/sql/driver"
	"fmt"
	"path"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
	"modernc.org/sqlite"
)

func init() {
	// pb_glob(pattern, name): case-insensitive shell glob over a file name.
	err := sqlite.RegisterDeterministicScalarFunction("pb_glob", 2,
		func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			pat, _ := args[0].(string)
			name, _ := args[1].(string)
			ok, err := GlobMatch(pat, name)
			if err != nil {
				return nil, err
			}
			if ok {
				return int64(1), nil
			}
			return int64(0), nil
		})
	if err != nil {
		panic(err)
	}
	// pb_contains(text, term): case-insensitive substring search.
	err = sqlite.RegisterDeterministicScalarFunction("pb_contains", 2,
		func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			text, _ := args[0].(string)
			term, _ := args[1].(string)
			if Contains(text, term) {
				return int64(1), nil
			}
			return int64(0), nil
		})
	if err != nil {
		panic(err)
	}
	// pb_shuffle(id, seed): a sort key that orders ids randomly by seed.
	err = sqlite.RegisterDeterministicScalarFunction("pb_shuffle", 2,
		func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			id, _ := args[0].(int64)
			seed, _ := args[1].(int64)
			return Shuffle(id, seed), nil
		})
	if err != nil {
		panic(err)
	}
}

var folder = cases.Fold()

// asciiForm maps ASCII bytes to what searchForm makes of them.
var asciiForm = func() (t [utf8.RuneSelf]byte) {
	for i := range t {
		c := byte(i)
		switch {
		case 'A' <= c && c <= 'Z':
			c += 'a' - 'A'
		case c == '_':
			c = ' '
		}
		t[i] = c
	}
	return t
}()

// searchForm folds s and treats underscores as spaces, so "long hair"
// finds the Danbooru tag long_hair.
func searchForm(s string) string { return strings.ReplaceAll(Fold(s), "_", " ") }

// searchBufs holds buffers for Contains.
var searchBufs = sync.Pool{New: func() any { return new([]byte) }}

// Contains reports whether term occurs in text, ignoring case. A search
// calls it for every description in the bag, so plain ASCII, which nearly
// all of them are, takes a shortcut around Unicode folding.
func Contains(text, term string) bool {
	buf := searchBufs.Get().(*[]byte)
	defer searchBufs.Put(buf)
	b := (*buf)[:0]
	for i := range len(text) {
		c := text[i]
		if c >= utf8.RuneSelf {
			return strings.Contains(searchForm(text), searchForm(term))
		}
		b = append(b, asciiForm[c])
	}
	*buf = b
	return bytes.Contains(b, []byte(searchForm(term)))
}

// Shuffle is an image's place in the random order that seed stands for.
func Shuffle(id, seed int64) int64 {
	mix := func(z uint64) uint64 { // splitmix64
		z += 0x9E3779B97F4A7C15
		z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
		z = (z ^ (z >> 27)) * 0x94D049BB133111EB
		return z ^ (z >> 31)
	}
	return int64(mix(uint64(id) ^ mix(uint64(seed))))
}

// Fold returns the case-insensitive comparison form of s.
func Fold(s string) string {
	for i := range len(s) {
		if s[i] >= utf8.RuneSelf {
			return folder.String(norm.NFC.String(s))
		}
	}
	return strings.ToLower(s)
}

// GlobMatch matches name against a case-insensitive glob (*, ?, [...]).
// Both shell-style [!...] and [^...] negated classes are accepted.
func GlobMatch(pattern, name string) (bool, error) {
	return path.Match(Fold(shellClass(pattern)), Fold(name))
}

func shellClass(p string) string { return strings.ReplaceAll(p, "[!", "[^") }

// ValidateGlob reports whether pattern is a well-formed glob.
func ValidateGlob(pattern string) error {
	if _, err := path.Match(shellClass(pattern), ""); err != nil {
		return fmt.Errorf("invalid name pattern %q: %w", pattern, err)
	}
	return nil
}

// HasGlobMeta reports whether s contains glob metacharacters.
func HasGlobMeta(s string) bool { return strings.ContainsAny(s, "*?[") }

// CleanLabel trims and collapses whitespace in a tag or metric name.
func CleanLabel(s string) string {
	return strings.Join(strings.FieldsFunc(norm.NFC.String(s), unicode.IsSpace), " ")
}

// LabelKey is the unique key for a tag or metric name.
func LabelKey(s string) string { return Fold(CleanLabel(s)) }

// ValidateLabel checks a tag or metric name.
func ValidateLabel(s string) error {
	c := CleanLabel(s)
	if c == "" {
		return fmt.Errorf("name must not be empty")
	}
	if len([]rune(c)) > 100 {
		return fmt.Errorf("name %q is longer than 100 characters", c)
	}
	for _, r := range c {
		if unicode.IsControl(r) {
			return fmt.Errorf("name %q contains control characters", c)
		}
	}
	return nil
}
