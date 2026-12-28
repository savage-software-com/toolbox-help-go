package helptest

import (
	"cmp"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	help "github.com/savage-software-com/toolbox-help-go"
)

func (s *Server) site(w http.ResponseWriter, _ *http.Request, _ visit) {
	out := s.Site
	out.Categories = s.labels(s.Site.Categories, func(q *question, slug string) bool { return q.category == slug })
	out.Tags = s.labels(s.Site.Tags, func(q *question, slug string) bool { return slices.Contains(q.tags, slug) })

	writeJSON(w, http.StatusOK, out)
}

// labels are labels with how many questions has has them, as Help counts
// them: all of the team's, also the private ones.
func (s *Server) labels(labels []help.Label, has func(*question, string) bool) []help.Label {
	out := []help.Label{}

	for _, l := range labels {
		l.Questions = 0

		for _, q := range s.questions {
			if has(q, l.Slug) {
				l.Questions++
			}
		}

		out = append(out, l)
	}

	return out
}

// sees reports whether v may see q: a public question, or v's own.
func (v visit) sees(q *question) bool { return q.public || (v.key() != "" && q.author == v.key()) }

// summary is q for v.
func (s *Server) summary(v visit, q *question) help.QuestionSummary {
	out := help.QuestionSummary{
		Number: q.number, Ref: ref(q.number, q.title), Title: q.title, Excerpt: excerpt(q.body, 200), Language: q.language,
		Tags: []help.Tag{}, Author: q.name, ByTeam: q.author == teamKey, Public: q.public, Pinned: q.pinned,
		Solved: q.accepted != "", Answers: len(q.answers), SameQuestion: len(q.same), Views: q.views,
		Mine: v.key() != "" && q.author == v.key(), Indexable: q.public && len(q.answers) > 0,
		CreatedAt: q.created.UTC(), ActivityAt: q.active.UTC(), Translations: []help.Translation{},
	}

	for _, t := range s.translations(q) {
		if t.public {
			out.Translations = append(out.Translations, help.Translation{
				Language: t.language, Number: t.number, Ref: ref(t.number, t.title), Indexable: len(t.answers) > 0,
				ActivityAt: t.active.UTC(),
			})
		}
	}

	if s.Site.URL != "" {
		out.URL = s.Site.URL + "/" + out.Ref
	}

	for _, c := range s.Site.Categories {
		if c.Slug == q.category {
			out.Category = &help.Label{Slug: c.Slug, Name: c.Name}
		}
	}

	for _, slug := range q.tags {
		for _, tag := range s.Site.Tags {
			if tag.Slug == slug {
				out.Tags = append(out.Tags, help.Tag{Slug: tag.Slug, Name: tag.Name})
			}
		}
	}

	return out
}

// translations are the other questions of q's group, by language.
func (s *Server) translations(q *question) []*question {
	var list []*question

	for _, t := range s.questions {
		if q.group != 0 && t.group == q.group && t != q {
			list = append(list, t)
		}
	}

	slices.SortStableFunc(list, func(a, b *question) int { return strings.Compare(a.language, b.language) })

	return list
}

// listed reports whether q is the question of its group a list shows v, as
// Help does: the one in v's language, else the Dutch one, else the first.
func (s *Server) listed(q *question, v visit) bool {
	rank := func(q *question) int {
		switch q.language {
		case v.l:
			return 0
		case "nl":
			return 1
		default:
			return 2
		}
	}

	return !slices.ContainsFunc(s.translations(q), func(t *question) bool {
		return v.sees(t) && cmp.Or(rank(t)-rank(q), t.number-q.number) < 0
	})
}

// sorts are how the list orders the questions, by the name of the API.
var sorts = map[string]func(a, b *question) int{
	help.SortNew: func(a, b *question) int { return b.created.Compare(a.created) },
	help.SortPopular: func(a, b *question) int {
		score := func(q *question) int { return len(q.same)*3 + len(q.answers)*2 + q.views/10 }

		return cmp.Or(score(b)-score(a), b.active.Compare(a.active))
	},
	help.SortUnanswered: func(a, b *question) int { return b.created.Compare(a.created) },
	help.SortSolved:     func(a, b *question) int { return b.active.Compare(a.active) },
}

// listQuery is what a request for a page of questions asks.
type listQuery struct {
	sort, words, category, tag string
	page                       int
	mine                       bool
}

// listQueryOf is the query of r.
func listQueryOf(r *http.Request) listQuery {
	query := r.URL.Query()

	page, err := strconv.Atoi(query.Get("page"))
	if err != nil || page < 1 {
		page = 1
	}

	return listQuery{
		sort: cmp.Or(query.Get("sort"), help.SortNew), words: strings.TrimSpace(query.Get("q")),
		category: query.Get("category"), tag: query.Get("tag"), page: page,
		mine: query.Get("mine") == "1" || query.Get("mine") == "true",
	}
}

// matches reports whether q is in the list the query asks for v.
func (lq listQuery) matches(q *question, v visit) bool {
	text := strings.ToLower(q.title + "\n" + q.body)

	for _, word := range strings.Fields(strings.ToLower(lq.words)) {
		if !strings.Contains(text, word) {
			return false
		}
	}

	return v.sees(q) && (!lq.mine || q.author == v.key()) && (lq.category == "" || q.category == lq.category) &&
		(lq.tag == "" || slices.Contains(q.tags, lq.tag)) && (lq.sort != help.SortUnanswered || len(q.answers) == 0) &&
		(lq.sort != help.SortSolved || q.accepted != "")
}

// plain reports whether the query is the first page of new without a
// search or filter, which has the pinned questions apart.
func (lq listQuery) plain() bool {
	return lq.page == 1 && lq.words == "" && lq.category == "" && lq.tag == "" && !lq.mine && lq.sort == help.SortNew
}

func (s *Server) list(w http.ResponseWriter, r *http.Request, v visit) {
	lq := listQueryOf(r)

	switch {
	case sorts[lq.sort] == nil:
		invalid(w, v.l, map[string]string{"sort": "new, popular, unanswered, solved"})

		return
	case lq.mine && v.member == nil:
		problem(w, http.StatusUnauthorized, help.CodeSignIn,
			t(v.l, "Log eerst in met een code per mail; stuur de sessie mee als Help-Member."))

		return
	}

	var found []*question

	for _, q := range s.questions {
		if lq.matches(q, v) && s.listed(q, v) {
			found = append(found, q)
		}
	}

	slices.SortStableFunc(found, sorts[lq.sort])

	out := help.QuestionList{Questions: []help.QuestionSummary{}, Pinned: []help.QuestionSummary{}, Page: lq.page}
	found = found[min((lq.page-1)*PageSize, len(found)):]
	out.More = len(found) > PageSize
	found = found[:min(len(found), PageSize)]

	// The pinned questions apart, and not twice.
	if lq.plain() {
		out.Pinned = s.pinned(v)
	}

	for _, q := range found {
		if !lq.plain() || !q.pinned {
			out.Questions = append(out.Questions, s.summary(v, q))
		}
	}

	writeJSON(w, http.StatusOK, out)
}

// pinned are the pinned questions v sees, at most five.
func (s *Server) pinned(v visit) []help.QuestionSummary {
	list := []help.QuestionSummary{}

	for _, q := range s.questions {
		if q.pinned && v.sees(q) && s.listed(q, v) && len(list) < 5 {
			list = append(list, s.summary(v, q))
		}
	}

	return list
}

// visible is the question of the address when v may see it; nil when it
// answered.
func (s *Server) visible(w http.ResponseWriter, r *http.Request, v visit) *question {
	number, err := strconv.Atoi(r.PathValue("number"))

	q := s.question(number)
	if err != nil || q == nil || !v.sees(q) {
		notFound(w, v.l)

		return nil
	}

	return q
}

func (s *Server) full(w http.ResponseWriter, r *http.Request, v visit) {
	q := s.visible(w, r, v)
	if q == nil {
		return
	}

	key := v.key()

	if key != q.author && r.URL.Query().Get("count") != "0" {
		q.views++
	}

	answers := slices.Clone(q.answers)
	newest := r.URL.Query().Get("answers") == help.AnswersNewest

	slices.SortStableFunc(answers, func(a, b *answer) int {
		switch {
		case a.id == q.accepted:
			return -1
		case b.id == q.accepted:
			return 1
		case newest:
			return b.created.Compare(a.created)
		default:
			return len(b.helpful) - len(a.helpful)
		}
	})

	out := help.Question{
		QuestionSummary: s.summary(v, q), Body: q.body, HTML: s.render(q, q.body), Images: []help.ImageRef{},
		Replies: []help.Answer{}, Marks: help.Marks{SameQuestion: q.same[key], Follows: key != "" && q.follows[key]},
		Can: help.Can{Answer: v.member != nil, Accept: key != "" && key == q.author, Mark: v.member != nil},
	}

	for _, img := range s.images {
		if img.question == q.number {
			out.Images = append(out.Images, help.ImageRef{ID: img.id, URL: s.imageURL(img), Width: img.width, Height: img.height})
		}
	}

	slices.SortFunc(out.Images, func(a, b help.ImageRef) int { return strings.Compare(a.ID, b.ID) })

	for _, a := range answers {
		out.Replies = append(out.Replies, help.Answer{
			ID: a.id, Author: a.name, ByTeam: a.author == teamKey, Body: a.body, HTML: s.render(q, a.body),
			Accepted: a.id == q.accepted, Helpful: len(a.helpful), Mine: key != "" && a.author == key,
			HelpfulByMe: a.helpful[key], CreatedAt: a.created.UTC(),
		})
	}

	writeJSON(w, http.StatusOK, out)
}

// checkText checks a text of field: filled in, at most most characters.
func checkText(fields map[string]string, l, field, text string, most int) string {
	text = strings.TrimSpace(text)

	switch {
	case text == "":
		fields[field] = t(l, "Vul dit in.")
	case len([]rune(text)) > most:
		fields[field] = fmt.Sprintf(t(l, "Hooguit %d tekens."), most)
	}

	return text
}

func (s *Server) ask(w http.ResponseWriter, r *http.Request, v visit) {
	var in help.NewQuestion
	if !readJSON(w, r, v.l, &in) {
		return
	}

	bad := map[string]string{}

	title := checkText(bad, v.l, "title", in.Title, 200)
	if bad["title"] == "" && len([]rune(title)) < 10 {
		bad["title"] = fmt.Sprintf(t(v.l, "Minstens %d tekens: stel je vraag in een zin."), 10)
	}

	body := checkText(bad, v.l, "body", in.Body, 20000)

	if in.Category != "" && !slices.ContainsFunc(s.Site.Categories, func(c help.Label) bool { return c.Slug == in.Category }) {
		bad["category"] = t(v.l, "Kies een categorie uit de lijst.")
	}

	// Tags that are not the Help's are left out, as Help does.
	var tags []string

	for _, slug := range in.Tags {
		if slices.ContainsFunc(s.Site.Tags, func(l help.Label) bool { return l.Slug == slug }) && !slices.Contains(tags, slug) {
			tags = append(tags, slug)
		}
	}

	if len(tags) > 5 {
		bad["tags"] = fmt.Sprintf(t(v.l, "Hooguit %d tags."), 5)
	}

	if len(bad) > 0 {
		invalid(w, v.l, bad)

		return
	}

	now := s.Now()
	q := &question{
		number: len(s.questions) + 1, title: title, body: body, language: v.l, category: in.Category, tags: tags,
		author: v.key(), name: v.member.name, same: map[string]bool{}, follows: map[string]bool{v.key(): true},
		created: now, active: now,
	}

	s.questions = append(s.questions, q)
	s.attach(q, v.key(), body)

	writeJSON(w, http.StatusCreated, s.summary(v, q))
}

// attach puts the images of text that uploader sent with q.
func (s *Server) attach(q *question, uploader, text string) {
	for _, m := range imageMarkdown.FindAllStringSubmatch(text, -1) {
		if img, ok := s.images[m[2]]; ok && img.uploader == uploader && img.question == 0 {
			img.question = q.number
		}
	}
}

// addAnswer gives q the answer body by author.
func (s *Server) addAnswer(q *question, body, author, name string, at time.Time) *answer {
	a := &answer{id: s.id("ans"), body: body, author: author, name: name, helpful: map[string]bool{}, created: at}
	q.answers = append(q.answers, a)
	q.active = at
	q.follows[author] = true

	return a
}

func (s *Server) answer(w http.ResponseWriter, r *http.Request, v visit) {
	q := s.visible(w, r, v)
	if q == nil {
		return
	}

	var in struct {
		Body string `json:"body"`
	}

	if !readJSON(w, r, v.l, &in) {
		return
	}

	bad := map[string]string{}

	body := checkText(bad, v.l, "body", in.Body, 20000)
	if len(bad) > 0 {
		invalid(w, v.l, bad)

		return
	}

	a := s.addAnswer(q, body, v.key(), v.member.name, s.Now())
	s.attach(q, v.key(), body)

	writeJSON(w, http.StatusCreated, help.AnswerResult{ID: a.id, CreatedAt: a.created.UTC()})
}

// toggle turns the mark of key in marks on or off, and is whether it is
// on now.
func toggle(marks map[string]bool, key string) bool {
	if marks[key] {
		delete(marks, key)

		return false
	}

	marks[key] = true

	return true
}

func (s *Server) same(w http.ResponseWriter, r *http.Request, v visit) {
	q := s.visible(w, r, v)
	if q == nil {
		return
	}

	if q.author == v.key() {
		forbidden(w, v.l)

		return
	}

	on := toggle(q.same, v.key())
	if on {
		q.follows[v.key()] = true
	}

	writeJSON(w, http.StatusOK, map[string]bool{"on": on})
}

func (s *Server) follow(w http.ResponseWriter, r *http.Request, v visit) {
	if q := s.visible(w, r, v); q != nil {
		writeJSON(w, http.StatusOK, map[string]bool{"on": toggle(q.follows, v.key())})
	}
}

// answerOf is the answer id of q, or nil.
func answerOf(q *question, id string) *answer {
	for _, a := range q.answers {
		if a.id == id {
			return a
		}
	}

	return nil
}

func (s *Server) accept(w http.ResponseWriter, r *http.Request, v visit) {
	q := s.visible(w, r, v)
	if q == nil {
		return
	}

	var in struct {
		Answer string `json:"answer"`
	}

	switch {
	case !readJSON(w, r, v.l, &in):
		return
	case q.author != v.key():
		forbidden(w, v.l)

		return
	case answerOf(q, in.Answer) == nil:
		notFound(w, v.l)

		return
	}

	on := q.accepted != in.Answer
	if q.accepted = ""; on {
		q.accepted = in.Answer
	}

	q.active = s.Now()

	writeJSON(w, http.StatusOK, map[string]bool{"on": on})
}

func (s *Server) report(w http.ResponseWriter, r *http.Request, v visit) {
	q := s.visible(w, r, v)
	if q == nil {
		return
	}

	var in struct {
		Answer string `json:"answer"`
		Reason string `json:"reason"`
	}

	if !readJSON(w, r, v.l, &in) {
		return
	}

	bad := map[string]string{}
	reason := checkText(bad, v.l, "reason", in.Reason, 500)

	switch {
	case len(bad) > 0:
		invalid(w, v.l, bad)
	case in.Answer != "" && answerOf(q, in.Answer) == nil:
		notFound(w, v.l)
	default:
		s.reports = append(s.reports, Report{Number: q.number, Answer: in.Answer, Reason: reason, By: v.member.email})
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) helpful(w http.ResponseWriter, r *http.Request, v visit) {
	q := s.visible(w, r, v)
	if q == nil {
		return
	}

	a := answerOf(q, r.PathValue("id"))

	switch {
	case a == nil:
		notFound(w, v.l)
	case a.author == v.key():
		forbidden(w, v.l)
	default:
		writeJSON(w, http.StatusOK, map[string]bool{"on": toggle(a.helpful, v.key())})
	}
}
