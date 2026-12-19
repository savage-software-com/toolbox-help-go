package helptest

import (
	"html"
	"regexp"
	"strconv"
	"strings"
)

// imageMarkdown is an image in a text: ![name](image:id).
var imageMarkdown = regexp.MustCompile(`!\[([^\]]*)\]\(image:([A-Za-z0-9_-]+)\)`)

// unaccented are letters with an accent and the letter without it, for an
// address.
var unaccented = strings.NewReplacer(
	"à", "a", "á", "a", "â", "a", "ä", "a", "è", "e", "é", "e", "ê", "e", "ë", "e", "ì", "i", "í", "i", "î", "i",
	"ï", "i", "ò", "o", "ó", "o", "ô", "o", "ö", "o", "ù", "u", "ú", "u", "û", "u", "ü", "u", "ç", "c", "ñ", "n",
)

// slug is text as a part of an address, at most most characters:
// small letters and digits, with dashes between.
func slug(text string, most int) string {
	var b strings.Builder

	dash := false

	for _, r := range unaccented.Replace(strings.ToLower(text)) {
		if (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			dash = true

			continue
		}

		if dash && b.Len() > 0 {
			b.WriteByte('-')
		}

		b.WriteRune(r)

		dash = false
	}

	out := b.String()
	if len(out) > most {
		out = strings.TrimRight(out[:most], "-")
	}

	return out
}

// ref is the number and the title of a question, for an address.
func ref(number int, title string) string {
	if s := slug(title, 80); s != "" {
		return strconv.Itoa(number) + "-" + s
	}

	return strconv.Itoa(number)
}

// excerpt is the start of a text without Markdown, on one line, at most
// most characters.
func excerpt(body string, most int) string {
	text := imageMarkdown.ReplaceAllString(body, "$1")
	text = strings.NewReplacer("**", "", "__", "", "`", "", "# ", "", "> ", "").Replace(text)
	text = strings.Join(strings.Fields(text), " ")

	if runes := []rune(text); len(runes) > most {
		cut := string(runes[:most])
		if i := strings.LastIndexByte(cut, ' '); i > most/2 {
			cut = cut[:i]
		}

		return strings.TrimRight(cut, " ,.;:") + "…"
	}

	return text
}

// render is a text of q as safe HTML: a paragraph per block, and the
// images of q at their signed addresses.
func (s *Server) render(q *question, source string) string {
	var out strings.Builder

	for _, block := range strings.Split(strings.ReplaceAll(source, "\r\n", "\n"), "\n\n") {
		block = strings.TrimSpace(block)
		if block == "" {
			continue
		}

		out.WriteString("<p>")

		last := 0

		for _, m := range imageMarkdown.FindAllStringSubmatchIndex(block, -1) {
			out.WriteString(lines(block[last:m[0]]))

			name, id := block[m[2]:m[3]], block[m[4]:m[5]]
			if img, ok := s.images[id]; ok && img.question == q.number {
				out.WriteString(`<img src="` + html.EscapeString(s.imageURL(img)) + `" alt="` + html.EscapeString(name) +
					`" width="` + strconv.Itoa(img.width) + `" height="` + strconv.Itoa(img.height) + `">`)
			} else {
				out.WriteString(html.EscapeString(name))
			}

			last = m[1]
		}

		out.WriteString(lines(block[last:]) + "</p>\n")
	}

	return out.String()
}

// lines is text as HTML, a line break where it has one.
func lines(text string) string {
	return strings.ReplaceAll(html.EscapeString(text), "\n", "<br>\n")
}
