package gettext

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"sync"
)

// Bundle loads catalogs from the usual directory layout,
// <locale>/LC_MESSAGES/<domain>.mo, as bindtextdomain does. A <domain>.po file
// is read when there is no .mo file. A Bundle is safe for concurrent use.
type Bundle struct {
	fsys  fs.FS
	mu    sync.Mutex
	cache map[string]*Catalog
}

// NewBundle returns a Bundle for fsys, such as os.DirFS("locale") or an
// embed.FS.
func NewBundle(fsys fs.FS) *Bundle {
	return &Bundle{fsys: fsys, cache: map[string]*Catalog{}}
}

// Load returns the catalog of exactly this locale and domain, or nil when
// there is no file for it.
func (b *Bundle) Load(locale, domain string) (*Catalog, error) {
	for _, name := range []string{locale, domain} {
		if name == "" || name == "." || name == ".." || strings.ContainsAny(name, `/\`) {
			return nil, nil
		}
	}
	base := locale + "/LC_MESSAGES/" + domain
	b.mu.Lock()
	defer b.mu.Unlock()
	if c, ok := b.cache[base]; ok {
		return c, nil
	}
	for _, format := range []struct {
		extension string
		parse     func([]byte) (*File, error)
	}{{".mo", ParseMO}, {".po", ParsePO}} {
		data, err := fs.ReadFile(b.fsys, base+format.extension)
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrInvalid) {
			continue
		}
		if err != nil {
			return nil, err
		}
		file, err := format.parse(data)
		if err != nil {
			return nil, fmt.Errorf("%s%s: %w", base, format.extension, err)
		}
		c := file.Catalog()
		b.cache[base] = c
		return c, nil
	}
	return nil, nil
}

// Translator translates one domain for a list of preferred languages. It has
// the methods of a Catalog and looks through the catalogs in order.
type Translator struct {
	chain
}

// Translator returns the translator of a domain for the languages, the most
// wanted first, such as "de_AT.UTF-8" or "sv", "de". Each language also uses
// its more general catalogs (de_AT, then de), and "C" or "POSIX" ends the
// list, as in GNU gettext. The translator is usable even when an error reports
// a broken catalog.
func (b *Bundle) Translator(domain string, languages ...string) (*Translator, error) {
	t := &Translator{}
	var seen []string
	var errs []error
	for _, language := range languages {
		if isCLocale(language) {
			break
		}
		for _, locale := range localeVariants(language) {
			if slices.Contains(seen, locale) {
				continue
			}
			seen = append(seen, locale)
			c, err := b.Load(locale, domain)
			if err != nil {
				errs = append(errs, err)
			}
			if c != nil {
				t.chain = append(t.chain, c)
			}
		}
	}
	return t, errors.Join(errs...)
}

// Gettext translates id.
func (t *Translator) Gettext(id string) string { return t.chain.Gettext(id) }

// PGettext translates id in a context.
func (t *Translator) PGettext(context, id string) string { return t.chain.PGettext(context, id) }

// NGettext translates the message for the number n.
func (t *Translator) NGettext(id, plural string, n int) string {
	return t.chain.NGettext(id, plural, n)
}

// NPGettext is NGettext for a message with a context.
func (t *Translator) NPGettext(context, id, plural string, n int) string {
	return t.chain.NPGettext(context, id, plural, n)
}

func isCLocale(locale string) bool {
	return locale == "C" || locale == "POSIX" || strings.HasPrefix(locale, "C.")
}

// localeVariants lists the names GNU gettext tries for a locale of the form
// language_TERRITORY.codeset@modifier, the most specific first.
func localeVariants(locale string) []string {
	rest, modifier, _ := strings.Cut(locale, "@")
	rest, codeset, _ := strings.Cut(rest, ".")
	language, territory, _ := strings.Cut(rest, "_")
	normalized := normalizeCodeset(codeset)

	const (
		hasNormalized = 1 << iota
		hasCodeset
		hasTerritory
		hasModifier
	)
	have := 0
	if modifier != "" {
		have |= hasModifier
	}
	if territory != "" {
		have |= hasTerritory
	}
	if codeset != "" {
		have |= hasCodeset
		if normalized != codeset {
			have |= hasNormalized
		}
	}
	var variants []string
	for mask := have; mask >= 0; mask-- {
		if mask&^have != 0 || mask&hasCodeset != 0 && mask&hasNormalized != 0 {
			continue
		}
		name := language
		if mask&hasTerritory != 0 {
			name += "_" + territory
		}
		if mask&hasCodeset != 0 {
			name += "." + codeset
		}
		if mask&hasNormalized != 0 {
			name += "." + normalized
		}
		if mask&hasModifier != 0 {
			name += "@" + modifier
		}
		variants = append(variants, name)
	}
	return variants
}

func normalizeCodeset(codeset string) string {
	var out strings.Builder
	onlyDigits := true
	for _, r := range strings.ToLower(codeset) {
		switch {
		case r >= 'a' && r <= 'z':
			onlyDigits = false
			out.WriteRune(r)
		case r >= '0' && r <= '9':
			out.WriteRune(r)
		}
	}
	if onlyDigits && out.Len() > 0 {
		return "iso" + out.String()
	}
	return out.String()
}

// LanguagesFromEnv returns the languages a command line program should use,
// from LANGUAGE, LC_ALL, LC_MESSAGES and LANG, as GNU gettext reads them. Pass
// os.Getenv. It returns nil for the C locale.
func LanguagesFromEnv(getenv func(string) string) []string {
	locale := ""
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if locale = getenv(name); locale != "" {
			break
		}
	}
	if locale == "" || isCLocale(locale) {
		return nil
	}
	if languages := strings.FieldsFunc(getenv("LANGUAGE"), func(r rune) bool { return r == ':' }); len(languages) > 0 {
		return languages
	}
	return []string{locale}
}
