package i18n

import (
	"context"
	"regexp"
	"slices"
	"testing"
	"testing/fstest"
)

// Every locale defines exactly the same keys.
func TestLocalesHaveTheSameKeys(t *testing.T) {
	en := claves(EN)
	if len(en) == 0 {
		t.Fatal("the English catalog is empty")
	}
	for _, l := range Locales[1:] {
		otras := claves(l)
		for _, k := range en {
			if _, ok := slices.BinarySearch(otras, k); !ok {
				t.Errorf("%s: missing key %q", l, k)
			}
		}
		for _, k := range otras {
			if _, ok := slices.BinarySearch(en, k); !ok {
				t.Errorf("%s: key %q does not exist in English", l, k)
			}
		}
	}
}

// Format verbs must match between locales, or a translation would print %!d(MISSING) or drop data.
func TestLocalesUseTheSameFormatVerbs(t *testing.T) {
	verbo := regexp.MustCompile(`%[-+# 0]*[0-9]*(?:\.[0-9]+)?[a-zA-Z%]`)
	for _, k := range claves(EN) {
		quiere := verbo.FindAllString(catalogos[EN][k], -1)
		for _, l := range Locales[1:] {
			if got := verbo.FindAllString(catalogos[l][k], -1); !slices.Equal(got, quiere) {
				t.Errorf("%s %q: verbs %v, English has %v", l, k, got, quiere)
			}
		}
	}
}

func TestParse(t *testing.T) {
	for in, quiere := range map[string]Locale{"en": EN, "ES": ES, " es ": ES} {
		if got, ok := Parse(in); !ok || got != quiere {
			t.Errorf("Parse(%q) = %q, %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "fr", "es-AR", "../en", "en;"} {
		if got, ok := Parse(in); ok || got != EN {
			t.Errorf("Parse(%q) = %q, %v; want EN, false", in, got, ok)
		}
	}
}

func TestDeAcceptLanguage(t *testing.T) {
	casos := map[string]Locale{
		"":                        EN,
		"es":                      ES,
		"es-AR,es;q=0.9,en;q=0.8": ES,
		"en-US,en;q=0.9,es;q=0.8": EN,
		"fr-FR,fr;q=0.9,es;q=0.5": ES,
		"fr-FR,de;q=0.9":          EN,
		"*":                       EN,
		"ES-es":                   ES,
	}
	for h, quiere := range casos {
		if got := DeAcceptLanguage(h); got != quiere {
			t.Errorf("DeAcceptLanguage(%q) = %q, want %q", h, got, quiere)
		}
	}
}

func TestTranslateWithFallback(t *testing.T) {
	ctx := context.Background()
	if got := T(ctx, "language.name"); got != "English" {
		t.Errorf("default locale: %q, want English", got)
	}
	es := ConLocale(ctx, ES)
	if got := T(es, "language.name"); got != "Español" {
		t.Errorf("es: %q", got)
	}
	if got := T(es, "no.such.key"); got != "no.such.key" {
		t.Errorf("missing key: %q", got)
	}
	viejo := catalogos
	t.Cleanup(func() { catalogos = viejo })
	catalogos = map[Locale]map[string]string{EN: {"solo.en": "only %d"}, ES: {}}
	if got := T(es, "solo.en", 3); got != "only 3" {
		t.Errorf("fallback to English: %q", got)
	}
}

func TestCargarRejectsDuplicateKeys(t *testing.T) {
	fsys := fstest.MapFS{
		"locales/en/a.json": {Data: []byte(`{"k": "a"}`)},
		"locales/en/b.json": {Data: []byte(`{"k": "b"}`)},
		"locales/es/a.json": {Data: []byte(`{"k": "a"}`)},
	}
	defer func() {
		if recover() == nil {
			t.Error("a key defined twice did not panic")
		}
	}()
	cargar(fsys)
}
