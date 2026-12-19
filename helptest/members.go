package helptest

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"  // the sizes of GIFs
	_ "image/jpeg" // and JPEGs
	_ "image/png"  // and PNGs
	"io"
	"net/http"
	"net/mail"
	"path"
	"slices"
	"strings"
	"time"

	help "github.com/savage-software-com/toolbox-help-go"
)

// normalEmail is email in small letters, and whether it is an address.
func normalEmail(email string) (string, bool) {
	email = strings.ToLower(strings.TrimSpace(email))
	address, err := mail.ParseAddress(email)

	return email, err == nil && address.Address == email && len(email) <= 254
}

func (s *Server) requestCode(w http.ResponseWriter, r *http.Request, v visit) {
	var in struct {
		Email string `json:"email"`
	}

	if !readJSON(w, r, v.l, &in) {
		return
	}

	email, ok := normalEmail(in.Email)
	if !ok {
		invalid(w, v.l, map[string]string{"email": t(v.l, "Een e-mailadres zoals naam@bedrijf.nl.")})

		return
	}

	now, recent := s.Now(), 0

	for _, c := range s.codes[email] {
		if c.made.After(now.Add(-time.Hour)) {
			recent++
		}

		// The code before it stops working.
		c.finished = true
	}

	if recent >= CodesPerHour {
		w.Header().Set("Retry-After", "3600")
		problem(w, http.StatusTooManyRequests, help.CodeTooMany, t(v.l,
			"Er zijn al vijf codes naar dit adres gestuurd. Kijk in je mail, of probeer het over een uur opnieuw."))

		return
	}

	s.codes[email] = append(s.codes[email], &code{digits: digits(), made: now})

	writeJSON(w, http.StatusAccepted, map[string]string{
		"message": t(v.l, "Als dit adres klopt, staat er een code in je mail. Hij werkt een kwartier."),
	})
}

// wrongCode answers that the code is wrong, expired or used.
func wrongCode(w http.ResponseWriter, l string) {
	writeJSON(w, http.StatusUnprocessableEntity, help.Error{
		Code: help.CodeCode,
		Message: t(l,
			"Deze code klopt niet, of is verlopen. Kijk of je de laatste code gebruikt, of vraag een nieuwe."),
		Fields: map[string]string{"code": t(l, "Deze code klopt niet, of is verlopen.")},
	})
}

// validCode reports whether digits is the last code of email, still
// working; a wrong try counts.
func (s *Server) validCode(email, digits string) (*code, bool) {
	list := s.codes[email]
	if len(list) == 0 || len(digits) != 6 {
		return nil, false
	}

	last := list[len(list)-1]
	if last.finished || last.tries >= 5 || !s.Now().Before(last.made.Add(CodeFor)) {
		return nil, false
	}

	if last.digits != digits {
		last.tries++

		return nil, false
	}

	return last, true
}

func (s *Server) signIn(w http.ResponseWriter, r *http.Request, v visit) {
	var in struct {
		Email string `json:"email"`
		Code  string `json:"code"`
	}

	if !readJSON(w, r, v.l, &in) {
		return
	}

	email, ok := normalEmail(in.Email)
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}

		return -1
	}, in.Code)

	c, valid := s.validCode(email, digits)
	if !ok || !valid {
		wrongCode(w, v.l)

		return
	}

	m, known := s.members[email]
	if !known && s.MembersLimit > 0 && len(s.members) >= s.MembersLimit {
		problem(w, http.StatusForbidden, help.CodeMembersLimit, t(v.l,
			"Deze Help heeft het grootste aantal leden van zijn pakket bereikt. Laat het team het weten via het contactadres."))

		return
	}

	if !known {
		name, _, _ := strings.Cut(email, "@")
		m = &member{email: email, name: name}
		s.members[email] = m
	}

	c.finished = true
	session := random(32)
	s.sessions[session] = email

	writeJSON(w, http.StatusCreated, help.Session{
		Session: session, ExpiresAt: s.Now().Add(SessionFor).UTC().Truncate(time.Second), New: !known,
		Member: help.Member{Name: m.name, Email: m.email},
	})
}

func (s *Server) signOut(w http.ResponseWriter, _ *http.Request, v visit) {
	delete(s.sessions, v.token)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) me(w http.ResponseWriter, _ *http.Request, v visit) {
	writeJSON(w, http.StatusOK, help.Member{Name: v.member.name, Email: v.member.email})
}

func (s *Server) setName(w http.ResponseWriter, r *http.Request, v visit) {
	var in struct {
		Name string `json:"name"`
	}

	if !readJSON(w, r, v.l, &in) {
		return
	}

	bad := map[string]string{}

	name := checkText(bad, v.l, "name", in.Name, 80)
	if len(bad) > 0 {
		invalid(w, v.l, bad)

		return
	}

	// What the member wrote shows the new name.
	v.member.name = name

	for _, q := range s.questions {
		if q.author == v.key() {
			q.name = name
		}

		for _, a := range q.answers {
			if a.author == v.key() {
				a.name = name
			}
		}
	}

	writeJSON(w, http.StatusOK, help.Member{Name: name, Email: v.member.email})
}

// imageKinds are the kinds of images Help takes.
var imageKinds = []string{"image/png", "image/jpeg", "image/webp", "image/gif"}

func (s *Server) upload(w http.ResponseWriter, r *http.Request, v visit) {
	data, err := io.ReadAll(io.LimitReader(r.Body, MaxImageBytes+1))

	switch {
	case err != nil:
		problem(w, http.StatusBadRequest, help.CodeBadImage, t(v.l, "De afbeelding kwam niet goed aan. Probeer het opnieuw."))

		return
	case len(data) > MaxImageBytes:
		problem(w, http.StatusRequestEntityTooLarge, help.CodeTooLarge,
			fmt.Sprintf(t(v.l, "Een afbeelding mag hooguit %d MB zijn."), MaxImageBytes>>20))

		return
	}

	kind := http.DetectContentType(data)

	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if !strings.HasPrefix(kind, "image/") || (err != nil && kind != "image/webp") || !slices.Contains(imageKinds, kind) {
		invalid(w, v.l, map[string]string{"image": t(v.l, "Kies een afbeelding: PNG, JPEG, WebP of GIF.")})

		return
	}

	img := &picture{
		id: s.id("img"), name: imageName(r.URL.Query().Get("name")), kind: kind, data: data, width: config.Width,
		height: config.Height, uploader: v.key(), token: random(16),
	}
	s.images[img.id] = img

	writeJSON(w, http.StatusCreated, help.Image{
		ID: img.id, Name: img.name, URL: s.imageURL(img), Markdown: "![" + img.name + "](image:" + img.id + ")",
	})
}

// imageName is the name of a file as the text beside its image: without
// its folder and extension and the signs of Markdown; "afbeelding" for
// none.
func imageName(name string) string {
	name = path.Base(strings.ReplaceAll(name, `\`, "/"))
	name = strings.TrimSuffix(name, path.Ext(name))
	name = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if strings.ContainsRune("[]()\\*_`", r) {
			return ' '
		}

		return r
	}, name)), " ")

	if runes := []rune(name); len(runes) > 80 {
		name = string(runes[:80])
	}

	if name == "" || name == "." || name == "/" {
		return "afbeelding"
	}

	return name
}

// imageURL is the signed address of img, which needs no key.
func (s *Server) imageURL(img *picture) string {
	return s.URL + "/api/v1/images/" + img.id + "?t=" + img.token
}

// serveImage sends an image at its signed address, to anyone who has it.
func (s *Server) serveImage(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()

	img, ok := s.images[r.PathValue("id")]
	if !ok || r.URL.Query().Get("t") != img.token {
		w.WriteHeader(http.StatusNotFound)

		return
	}

	w.Header().Set("Content-Type", img.kind)
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	_, _ = w.Write(img.data)
}
