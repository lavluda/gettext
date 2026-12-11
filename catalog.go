package gettext

// Catalog looks up the translations of one language and domain. Its methods
// follow the C functions gettext, ngettext, pgettext and npgettext: a message
// without a translation is returned as it is. A Catalog is safe for concurrent
// use, and a nil Catalog translates nothing.
type Catalog struct {
	messages map[string][]string
	rule     *PluralRule
	header   string
}

// Catalog returns the translations msgfmt would compile from the file. For a
// file with "domain" lines, only the default domain is included.
func (f *File) Catalog() *Catalog {
	c := &Catalog{messages: make(map[string][]string, len(f.Entries)), rule: germanic}
	for _, e := range f.Entries {
		if e.Domain != "" && e.Domain != "messages" {
			continue
		}
		if e.IsHeader() {
			if len(e.Str) > 0 {
				c.header = e.Str[0]
				if rule, ok := ParsePluralRule(headerField(c.header, "Plural-Forms")); ok {
					c.rule = rule
				}
			}
		} else if e.IsTranslated() {
			c.messages[e.key()] = e.Str
		}
	}
	return c
}

// Len returns the number of translated messages.
func (c *Catalog) Len() int {
	if c == nil {
		return 0
	}
	return len(c.messages)
}

// Header returns a field of the header, or "".
func (c *Catalog) Header(name string) string {
	if c == nil {
		return ""
	}
	return headerField(c.header, name)
}

func (c *Catalog) lookup(key string) (string, bool) {
	if c == nil {
		return "", false
	}
	forms, ok := c.messages[key]
	if !ok {
		return "", false
	}
	return forms[0], true
}

func (c *Catalog) lookupPlural(key string, n int) (string, bool) {
	if c == nil {
		return "", false
	}
	forms, ok := c.messages[key]
	if !ok {
		return "", false
	}
	// As in C, a negative number counts as a very large unsigned one.
	index := c.rule.Select(uint64(n))
	if index >= len(forms) {
		index = 0
	}
	return forms[index], true
}

// Lookup returns the translation of id, and whether there is one.
func (c *Catalog) Lookup(id string) (string, bool) { return c.lookup(id) }

// LookupContext is Lookup for a message with a context.
func (c *Catalog) LookupContext(context, id string) (string, bool) {
	return c.lookup(contextKey(context, id))
}

// LookupPlural returns the plural form of the translation of id for n.
func (c *Catalog) LookupPlural(id string, n int) (string, bool) { return c.lookupPlural(id, n) }

// LookupContextPlural is LookupPlural for a message with a context.
func (c *Catalog) LookupContextPlural(context, id string, n int) (string, bool) {
	return c.lookupPlural(contextKey(context, id), n)
}

// Gettext translates id.
func (c *Catalog) Gettext(id string) string { return chain{c}.Gettext(id) }

// PGettext translates id in a context.
func (c *Catalog) PGettext(context, id string) string { return chain{c}.PGettext(context, id) }

// NGettext translates the message for the number n. Without a translation it
// returns id when n is 1, and plural otherwise.
func (c *Catalog) NGettext(id, plural string, n int) string {
	return chain{c}.NGettext(id, plural, n)
}

// NPGettext is NGettext for a message with a context.
func (c *Catalog) NPGettext(context, id, plural string, n int) string {
	return chain{c}.NPGettext(context, id, plural, n)
}

// chain is a list of catalogs, the preferred one first.
type chain []*Catalog

func (ch chain) find(key string) (string, bool) {
	for _, c := range ch {
		if s, ok := c.lookup(key); ok {
			return s, true
		}
	}
	return "", false
}

func (ch chain) findPlural(key string, n int) (string, bool) {
	for _, c := range ch {
		if s, ok := c.lookupPlural(key, n); ok {
			return s, true
		}
	}
	return "", false
}

func (ch chain) Gettext(id string) string {
	if s, ok := ch.find(id); ok {
		return s
	}
	return id
}

func (ch chain) PGettext(context, id string) string {
	if s, ok := ch.find(contextKey(context, id)); ok {
		return s
	}
	return id
}

func (ch chain) NGettext(id, plural string, n int) string {
	if s, ok := ch.findPlural(id, n); ok {
		return s
	}
	return source(id, plural, n)
}

func (ch chain) NPGettext(context, id, plural string, n int) string {
	if s, ok := ch.findPlural(contextKey(context, id), n); ok {
		return s
	}
	return source(id, plural, n)
}

func source(id, plural string, n int) string {
	if n == 1 {
		return id
	}
	return plural
}
