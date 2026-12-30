package link

import "testing"

func TestFirst(t *testing.T) {
	for text, want := range map[string]string{
		"":                          "",
		"Buy milk":                  "",
		"https://example.com":       "https://example.com",
		"see http://example.com/a ": "http://example.com/a",
		"HTTPS://Example.com/A":     "https://Example.com/A",
		"https://a.example then https://b.example": "https://a.example",
		"one\nhttps://example.com/x\ntwo":          "https://example.com/x",
		"http://localhost:8080/?a=1&b=2#c":         "http://localhost:8080/?a=1&b=2#c",
		"http://[::1]:8080/":                       "http://[::1]:8080/",
		"https://example.com/日本語":                  "https://example.com/日本語",
		"Site:https://example.com":                 "https://example.com",

		// Punctuation around it.
		"See https://example.com/a_(b).":                "https://example.com/a_(b)",
		"(see https://example.com/a_(b))":               "https://example.com/a_(b)",
		"(https://example.com/a.), and":                 "https://example.com/a",
		"[https://example.com/a[1]]":                    "https://example.com/a[1]",
		"<https://example.com/a>":                       "https://example.com/a",
		"Is it https://example.com/?!":                  "https://example.com/",
		"**https://example.com/a**":                     "https://example.com/a",
		"`https://example.com/a`.":                      "https://example.com/a",
		`"https://example.com/a","https://b.example"`:   "https://example.com/a",
		"He said 'see https://example.com/a'.":          "https://example.com/a",
		"“https://example.com/a”":                       "https://example.com/a",
		"（https://example.com/a）。":                      "https://example.com/a",
		`https://example.com/?q="a;b"&c='d'`:            `https://example.com/?q="a;b"&c='d'`,
		"https://example.com/$(id);id&id|id":            "https://example.com/$(id);id&id|id",
		"https://example.com/it's":                      "https://example.com/it's",
		"https://web.example/https://example.com/a, ok": "https://web.example/https://example.com/a",

		// Markdown.
		"[docs](https://example.com/a_(b)), or":            "https://example.com/a_(b)",
		"[docs](https://a.example),[x](https://b.example)": "https://a.example",
		`[docs](https://example.com/a "Title")`:            "https://example.com/a",
		"[docs](<https://example.com/a>)":                  "https://example.com/a",
		"[https://a.example](https://b.example)":           "https://b.example",
		"[see https://a.example/x](https://b.example/y)":   "https://b.example/y",

		// No link, or none before the next.
		"https://":                                "",
		"https://… or http://.":                   "",
		"https:// https://example.com":            "https://example.com",
		"http:/example.com":                       "",
		"example.com":                             "",
		"file:///etc/passwd":                      "",
		"javascript:alert(1)":                     "",
		"mailto:sam@example.com":                  "",
		"ssh://example.com ftp://example.com":     "",
		"xhttps://example.com":                    "",
		"git+https://example.com/?https://a.b":    "",
		"git+https://a.example https://b.example": "https://b.example",
		"httpſ://example.com":                     "",
		"file:///a then https://example.com/b":    "https://example.com/b",
		"[https://a.example](javascript:alert)":   "https://a.example",
	} {
		if got := First(text); got != want {
			t.Errorf("First(%q) = %q, want %q", text, got, want)
		}
	}
}
