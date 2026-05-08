package main

import (
	"fmt"
	"strings"
)

// skipHeaders are headers we never want to copy from a pasted cURL command.
// Cookie is parsed separately; the others are connection/transport-level and
// will break our HTTP client if forwarded.
var skipHeaders = map[string]bool{
	"cookie":          true,
	"host":            true,
	"content-length":  true,
	"connection":      true,
	"accept-encoding": true,
}

// parseCurl extracts cookies and headers from a "Copy as cURL" string.
// Supports the bash form produced by Chromium and Firefox DevTools:
//
//	curl 'https://...' \
//	  -H 'header: value' \
//	  -b 'k=v; k=v' \
//	  --cookie 'k=v'
//
// Single- and double-quoted argument values are both accepted.
func parseCurl(input string) (cookies map[string]string, headers map[string]string, err error) {
	tokens, err := tokeniseShell(input)
	if err != nil {
		return nil, nil, err
	}
	cookies = map[string]string{}
	headers = map[string]string{}
	for i := 0; i < len(tokens); i++ {
		tok := tokens[i]
		switch tok {
		case "-H", "--header":
			if i+1 >= len(tokens) {
				continue
			}
			i++
			parseHeader(tokens[i], headers, cookies)
		case "-b", "--cookie":
			if i+1 >= len(tokens) {
				continue
			}
			i++
			parseCookieJar(tokens[i], cookies)
		default:
			// Inline form: -H'header: value' or --header='header: value'.
			if strings.HasPrefix(tok, "-H") && len(tok) > 2 {
				parseHeader(strings.TrimPrefix(tok, "-H"), headers, cookies)
			} else if strings.HasPrefix(tok, "--header=") {
				parseHeader(strings.TrimPrefix(tok, "--header="), headers, cookies)
			} else if strings.HasPrefix(tok, "-b") && len(tok) > 2 {
				parseCookieJar(strings.TrimPrefix(tok, "-b"), cookies)
			} else if strings.HasPrefix(tok, "--cookie=") {
				parseCookieJar(strings.TrimPrefix(tok, "--cookie="), cookies)
			}
		}
	}
	return cookies, headers, nil
}

func parseHeader(raw string, headers, cookies map[string]string) {
	idx := strings.Index(raw, ":")
	if idx <= 0 {
		return
	}
	name := strings.TrimSpace(raw[:idx])
	value := strings.TrimSpace(raw[idx+1:])
	lower := strings.ToLower(name)
	if lower == "cookie" {
		parseCookieJar(value, cookies)
		return
	}
	if skipHeaders[lower] {
		return
	}
	headers[canonicaliseHeader(name)] = value
}

func parseCookieJar(raw string, cookies map[string]string) {
	for _, part := range strings.Split(raw, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		eq := strings.Index(part, "=")
		if eq <= 0 {
			continue
		}
		name := strings.TrimSpace(part[:eq])
		value := strings.TrimSpace(part[eq+1:])
		cookies[name] = value
	}
}

// canonicaliseHeader returns the header name with each hyphen-separated word
// title-cased: "user-agent" → "User-Agent", "Sec-CH-UA" → "Sec-Ch-Ua".
func canonicaliseHeader(name string) string {
	parts := strings.Split(name, "-")
	for i, p := range parts {
		if p == "" {
			continue
		}
		lower := strings.ToLower(p)
		parts[i] = strings.ToUpper(lower[:1]) + lower[1:]
	}
	return strings.Join(parts, "-")
}

// tokeniseShell splits a shell-quoted string into argv-style tokens. Supports
// single quotes (literal), double quotes (with backslash escapes), backslash
// escapes outside quotes, and line continuations (`\` at end of line).
func tokeniseShell(s string) ([]string, error) {
	var tokens []string
	var cur strings.Builder
	inSingle := false
	inDouble := false
	escaped := false
	hasToken := false

	flush := func() {
		if hasToken {
			tokens = append(tokens, cur.String())
			cur.Reset()
			hasToken = false
		}
	}

	for i := 0; i < len(s); i++ {
		c := s[i]
		if escaped {
			if !(inDouble && c == '\n') {
				cur.WriteByte(c)
				hasToken = true
			}
			escaped = false
			continue
		}
		switch {
		case c == '\\' && !inSingle:
			escaped = true
		case c == '\'' && !inDouble:
			inSingle = !inSingle
			hasToken = true
		case c == '"' && !inSingle:
			inDouble = !inDouble
			hasToken = true
		case (c == ' ' || c == '\t' || c == '\n' || c == '\r') && !inSingle && !inDouble:
			flush()
		default:
			cur.WriteByte(c)
			hasToken = true
		}
	}
	if inSingle || inDouble {
		return nil, fmt.Errorf("unterminated quote in cURL input")
	}
	flush()
	return tokens, nil
}
