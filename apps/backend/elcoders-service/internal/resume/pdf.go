package resume

import (
	"bytes"
	"compress/zlib"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
)

const maxPDFBytes = 5 << 20
const maxTextBytes = 2 << 20

var (
	streamRE = regexp.MustCompile(`(?s)(.{0,256})stream\r?\n(.*?)\r?\nendstream`)
	textRE   = regexp.MustCompile(`(?s)\(((?:\\.|[^\\)])*)\)\s*(?:Tj|')`)
	arrayRE  = regexp.MustCompile(`(?s)\[(.*?)\]\s*TJ`)
	stringRE = regexp.MustCompile(`\(((?:\\.|[^\\)])*)\)`)
	mailRE   = regexp.MustCompile(`(?i)[a-z0-9.!#$%&'*+/=?^_` + "`" + `{|}~-]+@[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)+`)
	urlRE    = regexp.MustCompile(`(?i)(?:https?://)?(?:www\.)?(?:github\.com|linkedin\.com|[a-z0-9-]+\.[a-z]{2,})(?:/[^\s<>)]*)?`)
	phoneRE  = regexp.MustCompile(`(?:\+?\d[\d ()-]{7,}\d)`)
)

type Result struct {
	Text   string   `json:"text"`
	Emails []string `json:"emails"`
	Phones []string `json:"phones"`
	Links  []string `json:"links"`
}

// Parse extracts text strings from standard PDF text operators and inflates
// FlateDecode content streams. It does not execute embedded files or JavaScript.
func Parse(data []byte) (Result, error) {
	if len(data) == 0 || len(data) > maxPDFBytes || !bytes.HasPrefix(data, []byte("%PDF-")) {
		return Result{}, errors.New("a valid PDF up to 5 MB is required")
	}
	var chunks []string
	for _, match := range streamRE.FindAllSubmatch(data, -1) {
		content := match[2]
		if bytes.Contains(match[1], []byte("/FlateDecode")) {
			reader, openErr := zlib.NewReader(bytes.NewReader(content))
			if openErr != nil {
				continue
			}
			decoded, err := io.ReadAll(io.LimitReader(reader, maxTextBytes+1))
			_ = reader.Close()
			if err != nil || len(decoded) > maxTextBytes {
				continue
			}
			content = decoded
		}
		chunks = append(chunks, extractStrings(content)...)
	}
	if len(chunks) == 0 {
		chunks = extractStrings(data)
	}
	text := strings.Join(chunks, " ")
	if len(text) > maxTextBytes {
		text = text[:maxTextBytes]
	}
	return Result{Text: text, Emails: unique(mailRE.FindAllString(text, -1)), Phones: unique(phoneRE.FindAllString(text, -1)), Links: unique(urlRE.FindAllString(text, -1))}, nil
}

func extractStrings(content []byte) []string {
	var out []string
	for _, m := range textRE.FindAllSubmatch(content, -1) {
		if s := unescape(m[1]); s != "" {
			out = append(out, s)
		}
	}
	for _, m := range arrayRE.FindAllSubmatch(content, -1) {
		for _, part := range stringRE.FindAllSubmatch(m[1], -1) {
			if s := unescape(part[1]); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

func unescape(raw []byte) string {
	var b strings.Builder
	for i := 0; i < len(raw); i++ {
		if raw[i] != '\\' {
			b.WriteByte(raw[i])
			continue
		}
		i++
		if i >= len(raw) {
			break
		}
		switch raw[i] {
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case 'b', 'f':
			b.WriteByte(' ')
		case '\n':
		case '\r':
			if i+1 < len(raw) && raw[i+1] == '\n' {
				i++
			}
		case '(', ')', '\\':
			b.WriteByte(raw[i])
		default:
			if raw[i] >= '0' && raw[i] <= '7' {
				end := i + 1
				for end < len(raw) && end < i+3 && raw[end] >= '0' && raw[end] <= '7' {
					end++
				}
				n, _ := strconv.ParseInt(string(raw[i:end]), 8, 8)
				b.WriteByte(byte(n))
				i = end - 1
			} else {
				b.WriteByte(raw[i])
			}
		}
	}
	return strings.TrimSpace(b.String())
}

func unique(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v != "" && !seen[strings.ToLower(v)] {
			seen[strings.ToLower(v)] = true
			out = append(out, v)
		}
	}
	return out
}
