// Package i18n loads the setup catalogs.
//
// locales/<language>/<part>.json maps English text to that language's. The
// English text is the key, so what has no translation shows in English.
// locales/en lists every key of a part (each is its own value), which is
// what a translator starts from. locales/<language>/language.json names the
// language in itself. A new language is a new folder; nothing else changes.
//
// A value is put in by name, {dir}, so a language can order them its own
// way. Programs keep their errors, logs, and bot-facing text in English;
// whoever shows one to a person translates it there with Text, which also
// knows a message that has its values in it already.
package i18n

import (
	"embed"
	"encoding/json"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"
	"sync"
)

//go:embed locales
var files embed.FS

// English is the source language and what everything falls back to.
const English = "en"

// Language is one the catalogs have.
type Language struct {
	Tag  string `json:"tag"`
	Name string `json:"name"`
}

var languages = sync.OnceValue(func() []Language {
	entries, err := fs.ReadDir(files, "locales")
	if err != nil {
		return []Language{{Tag: English, Name: "English"}}
	}
	var out []Language
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		item := Language{Tag: entry.Name(), Name: entry.Name()}
		if about, err := readMap(path.Join("locales", item.Tag, "language.json")); err == nil && about["name"] != "" {
			item.Name = about["name"]
		}
		out = append(out, item)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if (out[i].Tag == English) != (out[j].Tag == English) {
			return out[i].Tag == English
		}
		return out[i].Tag < out[j].Tag
	})
	return out
})

// Languages are the languages to choose from, English first.
func Languages() []Language { return append([]Language(nil), languages()...) }

// Supported is tag as a catalog's, or "" when there is none (and for "",
// which is a person's choice to follow the system).
func Supported(tag string) string {
	tag = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(tag), "_", "-"))
	if tag == "" {
		return ""
	}
	primary, _, _ := strings.Cut(tag, "-")
	short := ""
	for _, language := range languages() {
		switch strings.ToLower(language.Tag) {
		case tag:
			return language.Tag
		case primary:
			short = language.Tag
		}
	}
	return short
}

// Match is the first of wanted (a choice, then the system's languages in
// its order) there is a catalog for, or English.
func Match(wanted ...string) string {
	for _, tag := range wanted {
		if found := Supported(tag); found != "" {
			return found
		}
	}
	return English
}

// Catalog is one part's messages in every language.
type Catalog struct {
	messages map[string]map[string]string
	patterns []pattern
}

type pattern struct {
	key     string
	literal int
	re      *regexp.Regexp
	names   []string
}

var placeholder = regexp.MustCompile(`\{([a-zA-Z][a-zA-Z0-9]*)\}`)

// Load reads a part. A part or file that is not there is simply English.
func Load(part string) *Catalog {
	c := &Catalog{messages: map[string]map[string]string{}}
	keys := map[string]bool{}
	for _, language := range languages() {
		messages, err := readMap(path.Join("locales", language.Tag, part+".json"))
		if err != nil {
			continue
		}
		c.messages[language.Tag] = messages
		for key := range messages {
			keys[key] = true
		}
	}
	for key := range keys {
		if p, ok := compile(key); ok {
			c.patterns = append(c.patterns, p)
		}
	}
	// The most specific first.
	sort.Slice(c.patterns, func(i, j int) bool {
		if c.patterns[i].literal != c.patterns[j].literal {
			return c.patterns[i].literal > c.patterns[j].literal
		}
		return c.patterns[i].key < c.patterns[j].key
	})
	return c
}

func compile(key string) (pattern, bool) {
	spots := placeholder.FindAllStringSubmatchIndex(key, -1)
	if len(spots) == 0 {
		return pattern{}, false
	}
	p := pattern{key: key}
	var expression strings.Builder
	expression.WriteString(`(?s)^`)
	at := 0
	for _, spot := range spots {
		expression.WriteString(regexp.QuoteMeta(key[at:spot[0]]))
		expression.WriteString(`(.*?)`)
		p.names = append(p.names, key[spot[2]:spot[3]])
		p.literal += spot[0] - at
		at = spot[1]
	}
	p.literal += len(key) - at
	// Little but values would match any message at all.
	if p.literal < 5 {
		return pattern{}, false
	}
	expression.WriteString(regexp.QuoteMeta(key[at:]) + `$`)
	p.re = regexp.MustCompile(expression.String())
	return p, true
}

// Messages is a language's map, for a page that translates itself.
func (c *Catalog) Messages(language string) map[string]string {
	out := make(map[string]string, len(c.messages[language]))
	for key, value := range c.messages[language] {
		out[key] = value
	}
	return out
}

// T is the message in language, with values put in: name, value, name,
// value.
func (c *Catalog) T(language, message string, values ...string) string {
	if translated := c.messages[language][message]; translated != "" {
		message = translated
	}
	return fill(message, values)
}

func fill(message string, values []string) string {
	if len(values) < 2 {
		return message
	}
	var pairs []string
	for i := 0; i+1 < len(values); i += 2 {
		pairs = append(pairs, "{"+values[i]+"}", values[i+1])
	}
	return strings.NewReplacer(pairs...).Replace(message)
}

// Text translates English that is ready to show, values and all: an error's
// text, a progress line. A value named error is translated as well, since
// it is a message itself; any other is shown as it is.
func (c *Catalog) Text(language, english string) string {
	return c.text(language, english, 0)
}

func (c *Catalog) text(language, english string, depth int) string {
	messages := c.messages[language]
	if language == English || len(messages) == 0 || english == "" {
		return english
	}
	if translated := messages[english]; translated != "" {
		return translated
	}
	for _, p := range c.patterns {
		if messages[p.key] == "" {
			continue
		}
		found := p.re.FindStringSubmatch(english)
		if found == nil {
			continue
		}
		var values []string
		for i, name := range p.names {
			value := found[i+1]
			if name == "error" && depth < 3 {
				value = c.text(language, value, depth+1)
			}
			values = append(values, name, value)
		}
		return fill(messages[p.key], values)
	}
	return english
}

func readMap(name string) (map[string]string, error) {
	data, err := files.ReadFile(name)
	if err != nil {
		return nil, err
	}
	var out map[string]string
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, err
	}
	return out, nil
}
