package envelope

import (
	"testing"
	"unicode/utf8"
)

func TestWordsDecodesEachWordForItself(t *testing.T) {
	for name, c := range map[string]struct{ in, want string }{
		"no words":                    {"plain = text ?= here", "plain = text ?= here"},
		"two charsets":                {"=?iso-8859-15?q?caf=E9_=A4?= =?windows-1252?q?=93q=94?=", "café €“q”"},
		"text around":                 {"Re: =?utf-8?Q?gr=C3=B8d?= (2)", "Re: grød (2)"},
		"base64 without padding":      {"=?UTF-8?B?8J+OhA?=", "🎄"},
		"a language":                  {"=?utf-8*en?Q?caf=C3=A9?=", "café"},
		"quotes in iso-8859-1":        {"=?iso-8859-1?Q?=93x=94?=", "“x”"},
		"a character split over two":  {"=?utf-8?Q?gr=C3?=\r\n =?UTF-8?Q?=B8d?=", "grød"},
		"split base64":                {"=?utf-8?B?8J+O?= =?utf-8?B?hA==?=", "🎄"},
		"white space in a word":       {"=?utf-8?Q?a b=C3=B8?=", "a bø"},
		"a question mark in a word":   {"=?utf-8?Q?who?s=C3=B8?=", "who?sø"},
		"raw windows-1252":            {"Bl\xe5b\xe6r \x96 5", "Blåbær – 5"},
		"raw UTF-8":                   {"Blåbær", "Blåbær"},
		"UTF-8 under a wrong charset": {"=?iso-8859-1?Q?gr=C3=B8d?=", "grød"},
		"an unknown charset":          {"=?x-no-such?Q?a=E9?= =?utf-8?Q?=C3=B8?=", "aéø"},
		"an unknown encoding":         {"=?utf-8?X?a?= =?utf-8?Q?=C3=B8?=", "=?utf-8?X?a?= ø"},
		"a word cut short":            {"=?utf-8?Q?=C3=B8?= =?utf-8?Q?abc", "ø =?utf-8?Q?abc"},
		"an empty word":               {"a =?utf-8?Q??= b", "a  b"},
		"a stray start":               {"=? =?utf-8?Q?=C3=B8?=", "=? ø"},
		"Japanese in two words":       {"=?iso-2022-jp?B?GyRCRnwbKEI=?= =?iso-2022-jp?B?GyRCS1wbKEI=?=", "日本"},
	} {
		if got := Words(c.in); got != c.want {
			t.Errorf("%s: %q reads as %q, want %q", name, c.in, got, c.want)
		}
	}
}

func FuzzWords(f *testing.F) {
	f.Add("=?utf-8?Q?gr=C3?= =?UTF-8?B?8J+OhA?= \xe5 =?utf-7?Q?+2D3eAA-?=")
	f.Fuzz(func(t *testing.T, v string) {
		if got := Words(v); !utf8.ValidString(got) {
			t.Errorf("%q reads as %q, not UTF-8", v, got)
		}
	})
}
