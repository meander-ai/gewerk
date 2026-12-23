package ui

import (
	"fmt"
	"html"
	"html/template"
	"path"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/meander-ai/gewerk/internal/adr"
)

// Die ADR-Dateien sind benutzerlesbare Markdown, aber keine vertrauenswürdige
// HTML-Quelle. Diese kleine Renderer-Implementierung unterstützt die im Repo
// verwendeten Bausteine und escaped jeden Text, statt Roh-HTML durchzureichen.
type mdBlock struct {
	kind     string
	level    int
	text     string
	lines    []string
	items    []string
	ordered  bool
	language string
}

var (
	adrReference    = regexp.MustCompile(`(?i)\bADR\s+([0-9]+)\b`)
	adrLabel        = regexp.MustCompile(`(?i)^(?:ADR\s+)?([0-9]+)$`)
	adrNumberPrefix = regexp.MustCompile(`^([0-9]+)`)
	orderedItem     = regexp.MustCompile(`^([0-9]+)[.)]\s+(.*)$`)
)

func renderADRMarkdown(source string, docs []*adr.Document) template.HTML {
	return renderMarkdown(source, adrHrefs(docs))
}

func renderADRInline(source string, docs []*adr.Document) template.HTML {
	return template.HTML(inlineMarkdown(source, adrHrefs(docs))) // #nosec G203 -- inlineMarkdown escaped alle Quellen
}

func adrHrefs(docs []*adr.Document) map[string]string {
	hrefs := map[string]string{}
	for _, doc := range docs {
		href := "/adr/" + doc.ID
		for _, key := range []string{doc.ID, doc.Filename, doc.Path,
			strings.TrimSuffix(doc.Filename, ".md"), strings.TrimSuffix(doc.Path, ".md")} {
			hrefs[key] = href
		}
	}
	return hrefs
}

func renderMarkdown(source string, hrefs map[string]string) template.HTML {
	var b strings.Builder
	for _, block := range markdownBlocks(source) {
		switch block.kind {
		case "heading":
			level := block.level
			if level < 1 {
				level = 1
			}
			if level > 6 {
				level = 6
			}
			fmt.Fprintf(&b, "<h%d>%s</h%d>", level, inlineMarkdown(block.text, hrefs), level)
		case "paragraph":
			fmt.Fprintf(&b, "<p>%s</p>", inlineMarkdown(block.text, hrefs))
		case "code":
			class := ""
			if block.language != "" {
				class = ` class="language-` + html.EscapeString(block.language) + `"`
			}
			fmt.Fprintf(&b, "<pre><code%s>%s</code></pre>", class, html.EscapeString(strings.Join(block.lines, "\n")))
		case "list":
			tag := "ul"
			if block.ordered {
				tag = "ol"
			}
			fmt.Fprintf(&b, "<%s>", tag)
			for _, item := range block.items {
				fmt.Fprintf(&b, "<li>%s</li>", inlineMarkdown(item, hrefs))
			}
			fmt.Fprintf(&b, "</%s>", tag)
		case "quote":
			fmt.Fprintf(&b, "<blockquote><p>%s</p></blockquote>", inlineMarkdown(block.text, hrefs))
		case "rule":
			b.WriteString("<hr>")
		}
	}
	// Alle dynamischen Teile wurden oben escaped oder aus bekannten Tags und
	// internen hrefs erzeugt. Daher ist dies kein Roh-HTML-Durchreichpfad.
	return template.HTML(b.String()) // #nosec G203 -- bewusst sicher konstruiert
}

func markdownBlocks(source string) []mdBlock {
	lines := strings.Split(strings.ReplaceAll(source, "\r\n", "\n"), "\n")
	var out []mdBlock
	for i := 0; i < len(lines); {
		line := lines[i]
		if strings.TrimSpace(line) == "" {
			i++
			continue
		}
		if marker, language, ok := fenceStart(line); ok {
			i++
			var code []string
			for i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), marker) {
				code = append(code, lines[i])
				i++
			}
			if i < len(lines) {
				i++
			}
			out = append(out, mdBlock{kind: "code", lines: code, language: language})
			continue
		}
		if level, text, ok := heading(line); ok {
			out = append(out, mdBlock{kind: "heading", level: level, text: text})
			i++
			continue
		}
		if strings.TrimSpace(line) == "---" || strings.TrimSpace(line) == "***" {
			out = append(out, mdBlock{kind: "rule"})
			i++
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(line), ">") {
			var quote []string
			for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), ">") {
				quote = append(quote, strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[i]), ">")))
				i++
			}
			out = append(out, mdBlock{kind: "quote", text: strings.Join(quote, " ")})
			continue
		}
		if _, ordered, ok := listItem(line); ok {
			block := mdBlock{kind: "list", ordered: ordered}
			for i < len(lines) {
				item, itemOrdered, ok := listItem(lines[i])
				if !ok || itemOrdered != ordered {
					break
				}
				block.items = append(block.items, item)
				i++
			}
			out = append(out, block)
			continue
		}

		start := i
		i++
		for i < len(lines) && strings.TrimSpace(lines[i]) != "" && !markdownBlockStart(lines[i]) {
			i++
		}
		out = append(out, mdBlock{kind: "paragraph", text: strings.Join(lines[start:i], "\n")})
	}
	return out
}

func markdownBlockStart(line string) bool {
	if _, _, ok := fenceStart(line); ok {
		return true
	}
	if _, _, ok := heading(line); ok {
		return true
	}
	if strings.TrimSpace(line) == "---" || strings.TrimSpace(line) == "***" || strings.HasPrefix(strings.TrimSpace(line), ">") {
		return true
	}
	_, _, ok := listItem(line)
	return ok
}

func fenceStart(line string) (marker, language string, ok bool) {
	trim := strings.TrimSpace(line)
	if len(trim) < 3 {
		return "", "", false
	}
	marker = trim[:3]
	if marker != "```" && marker != "~~~" {
		return "", "", false
	}
	return marker, strings.TrimSpace(trim[3:]), true
}

func heading(line string) (int, string, bool) {
	trim := strings.TrimLeft(line, " ")
	level := 0
	for level < len(trim) && level < 6 && trim[level] == '#' {
		level++
	}
	if level == 0 || level >= len(trim) || trim[level] != ' ' {
		return 0, "", false
	}
	return level, strings.TrimSpace(trim[level+1:]), true
}

func listItem(line string) (text string, ordered, ok bool) {
	trim := strings.TrimLeft(line, " ")
	if strings.HasPrefix(trim, "- ") || strings.HasPrefix(trim, "* ") || strings.HasPrefix(trim, "+ ") {
		return strings.TrimSpace(trim[2:]), false, true
	}
	if match := orderedItem.FindStringSubmatch(trim); match != nil {
		return match[2], true, true
	}
	return "", false, false
}

// inlineMarkdown rendert Inline-Markdown und erkennt ADR-Verweise auch ohne
// Markdown-Link. Unbekannte relative Dateiverweise bleiben lesbar, werden aber
// nicht als funktionierende UI-Route erfunden.
func inlineMarkdown(text string, hrefs map[string]string) string {
	var b strings.Builder
scan:
	for i := 0; i < len(text); {
		if text[i] == '`' {
			if end := strings.IndexByte(text[i+1:], '`'); end >= 0 {
				end += i + 1
				fmt.Fprintf(&b, "<code>%s</code>", html.EscapeString(text[i+1:end]))
				i = end + 1
				continue
			}
		}
		if text[i] == '[' {
			if label, target, end, ok := markdownLinkAt(text, i); ok {
				href, kind := markdownTarget(label, target, hrefs)
				switch kind {
				case "internal", "external", "fragment":
					rel := ""
					if kind == "external" {
						rel = ` rel="noopener noreferrer"`
					}
					fmt.Fprintf(&b, `<a href="%s"%s>%s</a>`, html.EscapeString(href), rel, html.EscapeString(label))
				case "missing":
					fmt.Fprintf(&b, "%s <span class=\"adr-fehlt\">(ADR fehlt)</span>", html.EscapeString(label))
				default:
					fmt.Fprintf(&b, "%s <code>%s</code>", html.EscapeString(label), html.EscapeString(target))
				}
				i = end
				continue
			}
		}
		for _, delimiter := range []string{"**", "__"} {
			if strings.HasPrefix(text[i:], delimiter) {
				if end := strings.Index(text[i+len(delimiter):], delimiter); end >= 0 {
					end += i + len(delimiter)
					fmt.Fprintf(&b, "<strong>%s</strong>", inlineMarkdown(text[i+len(delimiter):end], hrefs))
					i = end + len(delimiter)
					continue scan
				}
			}
		}
		if text[i] == '*' || text[i] == '_' {
			if end := strings.IndexByte(text[i+1:], text[i]); end >= 0 {
				end += i + 1
				fmt.Fprintf(&b, "<em>%s</em>", inlineMarkdown(text[i+1:end], hrefs))
				i = end + 1
				continue
			}
		}
		if match := adrReference.FindStringSubmatchIndex(text[i:]); match != nil && match[0] == 0 {
			id := canonicalADRID(text[i+match[2] : i+match[3]])
			if href, ok := hrefs[id]; ok {
				fmt.Fprintf(&b, `<a class="adr-ref" href="%s">ADR %s</a>`, html.EscapeString(href), id)
			} else {
				b.WriteString(html.EscapeString(text[i : i+match[1]]))
			}
			i += match[1]
			continue
		}

		start := i
		for i < len(text) {
			if text[i] == '`' || text[i] == '[' || text[i] == '*' || text[i] == '_' {
				break
			}
			if match := adrReference.FindStringSubmatchIndex(text[i:]); match != nil && match[0] == 0 {
				break
			}
			i++
		}
		if i == start {
			// Ein nicht geschlossenes Markdown-Zeichen ist normaler Text.
			_, size := utf8.DecodeRuneInString(text[i:])
			b.WriteString(html.EscapeString(text[i : i+size]))
			i += size
		} else {
			b.WriteString(html.EscapeString(text[start:i]))
		}
	}
	return b.String()
}

func markdownLinkAt(text string, start int) (label, target string, end int, ok bool) {
	closeLabel := strings.Index(text[start+1:], "](")
	if closeLabel < 0 {
		return "", "", start, false
	}
	closeLabel += start + 1
	closeTarget := strings.IndexByte(text[closeLabel+2:], ')')
	if closeTarget < 0 {
		return "", "", start, false
	}
	closeTarget += closeLabel + 2
	return text[start+1 : closeLabel], text[closeLabel+2 : closeTarget], closeTarget + 1, true
}

func markdownTarget(label, target string, hrefs map[string]string) (href, kind string) {
	target = strings.TrimSpace(target)
	if fields := strings.Fields(target); len(fields) > 0 {
		target = fields[0]
	}
	clean := strings.SplitN(target, "#", 2)[0]
	base := path.Base(strings.ReplaceAll(clean, "\\", "/"))
	for _, key := range []string{target, clean, base, strings.TrimSuffix(base, ".md")} {
		if href, ok := hrefs[key]; ok {
			return href, "internal"
		}
	}
	if match := adrLabel.FindStringSubmatch(strings.TrimSpace(label)); match != nil {
		if href, ok := hrefs[canonicalADRID(match[1])]; ok {
			return href, "internal"
		}
	}
	if id := adrIDFromTarget(base); id != "" {
		if href, ok := hrefs[id]; ok {
			return href, "internal"
		}
		return "", "missing"
	}
	if strings.HasPrefix(target, "https://") || strings.HasPrefix(target, "http://") {
		return target, "external"
	}
	if strings.HasPrefix(target, "#") {
		return target, "fragment"
	}
	return "", "file"
}

func adrIDFromTarget(base string) string {
	if ext := path.Ext(base); ext != "" && !strings.EqualFold(ext, ".md") {
		return ""
	}
	match := adrLabel.FindStringSubmatch(strings.TrimSuffix(base, ".md"))
	if match != nil {
		return canonicalADRID(match[1])
	}
	if match := adrNumberPrefix.FindStringSubmatch(base); match != nil {
		return canonicalADRID(match[1])
	}
	return ""
}

func canonicalADRID(value string) string {
	match := adrNumberPrefix.FindStringSubmatch(strings.TrimSpace(value))
	if match == nil {
		return strings.ToLower(strings.TrimSpace(value))
	}
	n, err := strconv.Atoi(match[1])
	if err != nil {
		return strings.ToLower(strings.TrimSpace(value))
	}
	return fmt.Sprintf("%04d", n)
}
