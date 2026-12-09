// Package i18n translates the text of the web UI. English is the default and the fallback;
// Spanish is the other locale.
//
// Messages live in embedded JSON files, one flat object per area and locale
// (locales/<locale>/<area>.json). Keys are dotted identifiers ("nav.home"); values are
// fmt format strings when the caller passes arguments. Every locale must define exactly
// the same keys (checked by the tests).
package i18n

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"
	"time"
)

// Locale is a supported UI language.
type Locale string

// Supported locales. EN is the default and the fallback for missing keys.
const (
	EN Locale = "en"
	ES Locale = "es"
)

// Locales lists the supported locales in the order the language switcher shows them.
var Locales = []Locale{EN, ES}

//go:embed locales
var archivos embed.FS

// catalogos holds the messages of every locale, loaded once at startup.
var catalogos = cargar(archivos)

// cargar reads every locales/<locale>/*.json file. A malformed file or a key defined twice
// in the same locale is a programming error and panics at startup.
func cargar(fsys fs.FS) map[Locale]map[string]string {
	out := map[Locale]map[string]string{}
	for _, l := range Locales {
		dir := path.Join("locales", string(l))
		entradas, err := fs.ReadDir(fsys, dir)
		if err != nil {
			panic(fmt.Sprintf("i18n: %s: %v", dir, err))
		}
		m := map[string]string{}
		for _, e := range entradas {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			b, err := fs.ReadFile(fsys, path.Join(dir, e.Name()))
			if err != nil {
				panic(fmt.Sprintf("i18n: %s: %v", e.Name(), err))
			}
			var parte map[string]string
			if err := json.Unmarshal(b, &parte); err != nil {
				panic(fmt.Sprintf("i18n: %s/%s: %v", l, e.Name(), err))
			}
			for k, v := range parte {
				if _, dup := m[k]; dup {
					panic(fmt.Sprintf("i18n: %s: key %q defined twice", l, k))
				}
				m[k] = v
			}
		}
		out[l] = m
	}
	return out
}

// Parse returns the locale named by s ("en", "es"), case-insensitively.
func Parse(s string) (Locale, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, l := range Locales {
		if string(l) == s {
			return l, true
		}
	}
	return EN, false
}

// DeAcceptLanguage picks the locale for an Accept-Language header: the first language
// whose primary tag is supported wins (q-values are ignored: browsers list languages in
// preference order); anything else is English.
func DeAcceptLanguage(h string) Locale {
	for _, parte := range strings.Split(h, ",") {
		tag, _, _ := strings.Cut(strings.TrimSpace(parte), ";")
		primario, _, _ := strings.Cut(tag, "-")
		if l, ok := Parse(primario); ok {
			return l
		}
	}
	return EN
}

type claveLocale struct{}

// ConLocale returns a derived context that carries the locale.
func ConLocale(ctx context.Context, l Locale) context.Context {
	return context.WithValue(ctx, claveLocale{}, l)
}

// De returns the locale of the context, or EN if none was set.
func De(ctx context.Context) Locale {
	if l, ok := ctx.Value(claveLocale{}).(Locale); ok {
		return l
	}
	return EN
}

// T translates key into the locale of ctx.
func T(ctx context.Context, key string, args ...any) string {
	return De(ctx).T(key, args...)
}

// T translates key; with arguments the message is a fmt format string. A key missing in
// the locale falls back to English, and a key missing everywhere is returned as is.
func (l Locale) T(key string, args ...any) string {
	msg, ok := catalogos[l][key]
	if !ok {
		if msg, ok = catalogos[EN][key]; !ok {
			msg = key
		}
	}
	if len(args) > 0 {
		return fmt.Sprintf(msg, args...)
	}
	return msg
}

// N translates a message that depends on a count: it uses key+".one" when n == 1 and
// key+".other" otherwise, passing n as the first format argument.
func N(ctx context.Context, key string, n int, args ...any) string {
	sufijo := ".other"
	if n == 1 {
		sufijo = ".one"
	}
	return T(ctx, key+sufijo, append([]any{n}, args...)...)
}

// Prefijo returns every message of the context's locale whose key starts with prefix
// (with English fallback); it is how client-side scripts get their strings.
func Prefijo(ctx context.Context, prefix string) map[string]string {
	l := De(ctx)
	out := map[string]string{}
	for k := range catalogos[EN] {
		if strings.HasPrefix(k, prefix) {
			out[k] = l.T(k)
		}
	}
	return out
}

// Fecha formats a date (no time) the way the locale writes it.
func Fecha(ctx context.Context, t time.Time) string {
	return t.Format(De(ctx).T("format.date"))
}

// FechaHora formats a date and time (with seconds) the way the locale writes it.
func FechaHora(ctx context.Context, t time.Time) string {
	return t.Format(De(ctx).T("format.datetime"))
}

// FechaMinutos formats a date and time without seconds the way the locale writes it.
func FechaMinutos(ctx context.Context, t time.Time) string {
	return t.Format(De(ctx).T("format.datetime_minutes"))
}

// Nombre is the name of the locale in its own language, for the language switcher.
func (l Locale) Nombre() string {
	return l.T("language.name")
}

// claves returns the sorted keys of a locale (for tests).
func claves(l Locale) []string {
	out := make([]string, 0, len(catalogos[l]))
	for k := range catalogos[l] {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
