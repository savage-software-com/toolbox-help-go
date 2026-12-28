package help_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	help "github.com/savage-software-com/toolbox-help-go"
	"github.com/savage-software-com/toolbox-help-go/helptest"
)

// server is a Help in memory.
func server(t *testing.T) *helptest.Server {
	t.Helper()

	srv := helptest.New()
	t.Cleanup(srv.Close)

	return srv
}

// client is a client of srv with its secret key, whose requests and
// answers are checked against the contract.
func client(t *testing.T, srv *helptest.Server, options ...help.Option) *help.Client {
	t.Helper()

	c, err := help.New(helptest.SecretKey, append([]help.Option{
		help.WithBaseURL(srv.BaseURL()), help.WithHTTPClient(checked(t, srv.BaseURL())), help.WithUserAgent("test-site/1"),
	}, options...)...)
	if err != nil {
		t.Fatal(err)
	}

	return c
}

// signIn signs email in with the code "mailed", and is the context of the
// member's requests.
func signIn(t *testing.T, srv *helptest.Server, c *help.Client, email string) (*help.Session, context.Context) {
	t.Helper()

	if _, err := c.RequestCode(t.Context(), email); err != nil {
		t.Fatal(err)
	}

	session, err := c.SignIn(t.Context(), email, srv.LastCode(email))
	if err != nil {
		t.Fatal(err)
	}

	return session, help.WithSession(t.Context(), session.Session)
}

// apiErr is the Error of err, with code and status, or the test fails.
func apiErr(t *testing.T, err error, code string, status int) help.Error {
	t.Helper()

	var e *help.Error
	if !errors.As(err, &e) || e.Code != code || e.Status != status || e.Message == "" {
		t.Fatalf("want %s (%d), got %#v", code, status, err)
	}

	if !help.IsCode(err, code) {
		t.Fatalf("IsCode(%s) is false", code)
	}

	return *e
}

func TestNewRefusesWhatIsNoKey(t *testing.T) {
	for _, key := range []string{"", "agenda_sk_123", "help_xx_1", "help_sk"} {
		if _, err := help.New(key); err == nil {
			t.Errorf("New(%q) took it", key)
		}
	}

	if c, err := help.New(" " + helptest.SecretKey + "\n"); err != nil || !c.Secret() {
		t.Errorf("a secret key: %v", err)
	}

	if c, err := help.New(helptest.PublicKey); err != nil || c.Secret() {
		t.Errorf("a public key: %v", err)
	}
}

// A question names its public translations, with their own number and
// address, and a list shows one of them, in the language asked. A private
// one is nowhere, also not for the member who asked it.
func TestTranslations(t *testing.T) {
	srv := server(t)
	c := client(t, srv)
	_, giulia := signIn(t, srv, c, "giulia@agriturismosanna.test")

	ask := func(lang, title string) int {
		t.Helper()

		q, err := c.Ask(help.WithLanguage(giulia, lang), help.NewQuestion{Title: title, Body: "The same, translated."})
		if err != nil || len(q.Translations) != 0 {
			t.Fatalf("ask: %+v, %v", q, err)
		}

		return q.Number
	}

	english := ask("en", "How do I link an instalment to a purchase?")
	italian := ask("it", "Come collego un acconto a un acquisto?")

	if !srv.Translate(2, english, italian) || srv.Translate(2, 999) {
		t.Fatal("Translate")
	}

	srv.Publish(english)

	for name, ctx := range map[string]context.Context{"a visitor": t.Context(), "the member": giulia} {
		q, err := c.Question(ctx, 2, nil)
		if err != nil || len(q.Translations) != 1 || q.Translations[0].Number != english ||
			q.Translations[0].Language != "en" || q.Translations[0].Indexable || q.Translations[0].ActivityAt.IsZero() ||
			!strings.HasSuffix(q.Translations[0].Ref, "-how-do-i-link-an-instalment-to-a-purchase") {
			t.Errorf("%s: %+v, %v", name, q.Translations, err)
		}
	}

	srv.TeamAnswer(english, "Open the bank line and choose Link.")

	for lang, want := range map[string]int{"nl": 2, "en": english, "it": 2} {
		list, err := c.Questions(help.WithLanguage(t.Context(), lang), help.ListQuery{})
		if err != nil {
			t.Fatal(err)
		}

		var shown []int

		for _, q := range list.Questions {
			if q.Number == 2 || q.Number == english || q.Number == italian {
				shown = append(shown, q.Number)

				if len(q.Translations) != 1 || !q.Translations[0].Indexable {
					t.Errorf("%s: %d has %+v", lang, q.Number, q.Translations)
				}
			}
		}

		if !slices.Equal(shown, []int{want}) {
			t.Errorf("%s: the list shows %v, want %d", lang, shown, want)
		}
	}
}

// The Help: its name, address, categories and tags with their counts.
func TestSite(t *testing.T) {
	srv := server(t)

	site, err := client(t, srv).Site(t.Context())
	if err != nil || site.Name != "Savage Software" || site.URL != "https://www.savage-software.test/nl/help" ||
		site.ContactEmail != "support@savage-software.test" || len(site.Categories) != 5 || len(site.Tags) != 7 {
		t.Fatalf("site %+v, %v", site, err)
	}

	if flow, two := site.Categories[0], site.Tags[6]; flow.Slug != "flow" || flow.Name != "Flow" || flow.Questions != 4 ||
		two.Slug != "tweede-stap" || two.Questions != 1 {
		t.Fatalf("labels %+v %+v", flow, two)
	}
}

// The questions a visitor sees, sorted, searched and filtered, in pages.
func TestQuestions(t *testing.T) {
	srv := server(t)
	c := client(t, srv)
	ctx := t.Context()

	list, err := c.Questions(ctx, help.ListQuery{})
	if err != nil || list.Page != 1 || list.More || len(list.Pinned) != 1 || len(list.Questions) != 8 ||
		list.Pinned[0].Number != 1 || list.Questions[0].Title != "Kunnen klanten zelf een afspraak inplannen bij mij?" {
		t.Fatalf("the list %+v, %v", list, err)
	}

	for _, q := range list.Questions {
		if !q.Public || q.Mine || q.URL != "https://www.savage-software.test/nl/help/"+q.Ref || q.Number == 6 {
			t.Errorf("question %d: %+v", q.Number, q)
		}
	}

	solved, _ := c.Questions(ctx, help.ListQuery{Sort: help.SortSolved})
	if first := solved.Questions[0]; len(solved.Questions) != 5 || len(solved.Pinned) != 0 ||
		first.Ref != "8-can-i-pay-for-shop-subscriptions-with-paypal" || !first.Solved || first.Language != "en" ||
		first.Category.Slug != "shop" {
		t.Fatalf("solved %+v", solved)
	}

	popular, _ := c.Questions(ctx, help.ListQuery{Sort: help.SortPopular, Tag: "facturen"})
	if len(popular.Questions) != 1 || popular.Questions[0].Number != 3 || popular.Questions[0].Tags[1].Name != "Facturen" {
		t.Fatalf("popular with a tag %+v", popular)
	}

	found, _ := c.Questions(ctx, help.ListQuery{Query: "Deelbetaling inkoop", Category: "flow"})
	if len(found.Questions) != 1 || found.Questions[0].Number != 2 || found.Questions[0].SameQuestion != 3 ||
		found.Questions[0].Answers != 2 || found.Questions[0].Author != "Marieke Vos" {
		t.Fatalf("found %+v", found)
	}

	unanswered, _ := c.Questions(ctx, help.ListQuery{Sort: help.SortUnanswered, Page: 2})
	if unanswered.Page != 2 || len(unanswered.Questions) != 0 || unanswered.More {
		t.Fatalf("page 2 %+v", unanswered)
	}

	if _, err = c.Questions(ctx, help.ListQuery{Mine: true}); !errors.Is(err, help.ErrNoSession) {
		t.Fatalf("mine without a session: %v", err)
	}
}

// A question with its answers, the accepted one first.
func TestQuestion(t *testing.T) {
	srv := server(t)
	c := client(t, srv)
	ctx := t.Context()

	q, err := c.Question(ctx, 2, nil)
	if err != nil || q.Ref != "2-hoe-koppel-ik-een-deelbetaling-aan-een-inkoop" || q.Views != 88 || len(q.Replies) != 2 ||
		!q.Replies[0].Accepted || !q.Replies[0].ByTeam || q.Replies[0].Helpful != 3 || q.Replies[1].Author != "Pieter de Boer" ||
		!q.Indexable || !q.Solved || !strings.HasPrefix(q.HTML, "<p>We betalen") || q.Can.Answer || q.Can.Mark ||
		q.Marks.Follows || len(q.Images) != 0 {
		t.Fatalf("question 2 %+v, %v", q, err)
	}

	if q, _ = c.Question(ctx, 2, &help.QuestionQuery{Answers: help.AnswersNewest, NoCount: true}); q.Views != 88 ||
		!q.Replies[0].Accepted {
		t.Fatalf("not counted, the accepted first %+v", q)
	}

	if q, _ = c.Question(ctx, 3, &help.QuestionQuery{Answers: help.AnswersNewest}); q.Replies[0].Author != "Emma Clarke" ||
		q.Solved {
		t.Fatalf("the newest first %+v", q.Replies)
	}

	// The private question is not for any key.
	_, err = c.Question(ctx, 6, nil)
	if e := apiErr(t, err, help.CodeNotFound, http.StatusNotFound); !help.IsNotFound(err) ||
		e.Message != "Deze vraag bestaat niet, of je mag hem niet zien." {
		t.Fatalf("private %+v", e)
	}

	_, err = c.Question(help.WithLanguage(ctx, "it"), 99, nil)
	if e := apiErr(
		t,
		err,
		help.CodeNotFound,
		http.StatusNotFound,
	); e.Message != "Questa domanda non esiste, o non puoi vederla." {
		t.Fatalf("in Italian %+v", e)
	}
}

// A customer signs in with a code, asks privately, the team answers, and
// the question becomes public.
func TestMembers(t *testing.T) {
	srv := server(t)
	c := client(t, srv, help.WithDefaultLanguage("en"))
	ctx := t.Context()

	message, err := c.RequestCode(ctx, "Lara@Example.test")
	if err != nil || message != "If this address is right, a code is in your mail. It works for a quarter of an hour." {
		t.Fatalf("code %q, %v", message, err)
	}

	_, err = c.SignIn(ctx, "lara@example.test", "000000")
	if e := apiErr(t, err, help.CodeCode, http.StatusUnprocessableEntity); e.Fields["code"] == "" {
		t.Fatalf("a wrong code %+v", e)
	}

	session, lara := signIn(t, srv, c, "lara@example.test")
	if !session.New || session.Member.Name != "lara" || session.ExpiresAt.Before(time.Now().Add(29*24*time.Hour)) {
		t.Fatalf("session %+v", session)
	}

	if me, err := c.SetName(lara, " Lara Mol "); err != nil || me.Name != "Lara Mol" || me.Email != "lara@example.test" {
		t.Fatalf("name %+v, %v", me, err)
	}

	if me, err := c.Me(lara); err != nil || me.Name != "Lara Mol" {
		t.Fatalf("me %+v, %v", me, err)
	}

	asked, err := c.Ask(lara, help.NewQuestion{
		Title: "How do I export my customers from Agenda?", Body: "I want a CSV of all customers.", Category: "agenda",
		Tags: []string{"afspraken", "nothing"},
	})
	if err != nil || asked.Number != 11 || asked.Public || !asked.Mine || asked.Author != "Lara Mol" || asked.Language != "en" ||
		len(asked.Tags) != 1 || asked.Indexable {
		t.Fatalf("asked %+v, %v", asked, err)
	}

	// The contract says what is too short too; Help answers it all the same.
	loose := client(t, srv, help.WithHTTPClient(checkedAnswers(t, srv.BaseURL())))

	_, err = loose.Ask(help.WithLanguage(lara, "it"), help.NewQuestion{Title: "Corta", Body: "", Category: "nothing"})
	if e := apiErr(t, err, help.CodeInvalid, http.StatusUnprocessableEntity); !help.IsInvalid(err) ||
		e.Message != "Non è tutto giusto; vedi ogni campo." || len(e.Fields) != 3 ||
		e.Fields["title"] != "Almeno 10 caratteri: fai la tua domanda in una frase." || e.Fields["body"] != "Compila questo campo." {
		t.Fatalf("invalid %+v", e)
	}

	mine, err := c.Questions(lara, help.ListQuery{Mine: true})
	if err != nil || len(mine.Questions) != 1 || mine.Questions[0].Number != 11 {
		t.Fatalf("mine %+v, %v", mine, err)
	}

	// Someone else, or no one, does not see it.
	_, other := signIn(t, srv, c, "marieke@vosinterieur.test")

	for _, ctx := range []context.Context{ctx, other} {
		if _, err := c.Question(ctx, 11, nil); !help.IsNotFound(err) {
			t.Fatalf("the private question for someone else: %v", err)
		}
	}

	// The team answers it in Help; Lara accepts and thanks.
	answerID := srv.TeamAnswer(11, "Choose «Export» under Customers.")

	q, err := c.Question(lara, 11, nil)
	if err != nil || len(q.Replies) != 1 || !q.Can.Accept || !q.Can.Answer || !q.Marks.Follows || q.Views != 0 {
		t.Fatalf("Lara's question %+v, %v", q, err)
	}

	if on, err := c.Accept(lara, 11, answerID); err != nil || !on {
		t.Fatalf("accept %v, %v", on, err)
	}

	if _, err := c.Answer(lara, 11, "Thank you, it works."); err != nil {
		t.Fatal(err)
	}

	if on, err := c.ToggleFollow(lara, 11); err != nil || on {
		t.Fatalf("Lara followed her question already: %v, %v", on, err)
	}

	_, err = c.ToggleSame(lara, 11)
	apiErr(t, err, help.CodeForbidden, http.StatusForbidden)

	// The team makes it public: now everyone reads it, and marks it.
	srv.Publish(11)

	if q, err = c.Question(ctx, 11, nil); err != nil || !q.Public || !q.Solved || !q.Indexable || !q.Replies[0].Accepted ||
		q.Replies[1].Author != "Lara Mol" {
		t.Fatalf("the public question %+v, %v", q, err)
	}

	if on, err := c.ToggleSame(other, 11); err != nil || !on {
		t.Fatalf("same %v, %v", on, err)
	}

	if on, err := c.ToggleHelpful(other, 11, answerID); err != nil || !on {
		t.Fatalf("helpful %v, %v", on, err)
	}

	if on, _ := c.ToggleHelpful(other, 11, answerID); on {
		t.Fatal("helpful twice is off")
	}

	_, err = c.ToggleHelpful(lara, 11, q.Replies[1].ID)
	apiErr(t, err, help.CodeForbidden, http.StatusForbidden)

	_, err = c.ToggleHelpful(other, 11, "nothing")
	apiErr(t, err, help.CodeNotFound, http.StatusNotFound)

	_, err = c.Accept(other, 11, answerID)
	apiErr(t, err, help.CodeForbidden, http.StatusForbidden)

	if err := c.Report(other, 11, q.Replies[1].ID, "Advertising."); err != nil {
		t.Fatal(err)
	}

	err = c.Report(other, 11, "", " ")
	if e := apiErr(t, err, help.CodeInvalid, http.StatusUnprocessableEntity); e.Fields["reason"] != "Fill this in." {
		t.Fatalf("no reason %+v", e)
	}

	if reports := srv.Reports(); len(reports) != 1 || reports[0].Answer != q.Replies[1].ID ||
		reports[0].By != "marieke@vosinterieur.test" {
		t.Fatalf("reports %+v", reports)
	}

	q, _ = c.Question(other, 11, nil)
	if !q.Marks.SameQuestion || !q.Marks.Follows || q.Can.Accept || !q.Can.Mark || q.SameQuestion != 1 || q.Mine {
		t.Fatalf("Marieke's marks %+v", q)
	}

	// Signing out ends the session.
	if err := c.SignOut(lara); err != nil {
		t.Fatal(err)
	}

	_, err = c.Me(lara)
	if apiErr(t, err, help.CodeSignedOut, http.StatusUnauthorized); !help.IsSignedOut(err) {
		t.Fatal("not signed out")
	}

	if _, err = c.Me(ctx); !errors.Is(err, help.ErrNoSession) {
		t.Fatalf("no session: %v", err)
	}

	// A team with Danish customers asks in Danish (HLP-105); the contract
	// holds for it.
	loose = client(t, srv, help.WithHTTPClient(checkedAnswers(t, srv.BaseURL())))
	if _, err := loose.Questions(help.WithLanguage(ctx, "da"), help.ListQuery{}); err != nil {
		t.Fatalf("in Danish: %v", err)
	}
}

// The codes: five an hour, each for a quarter of an hour, the last only;
// a member, while the Help has room.
func TestCodes(t *testing.T) {
	srv := server(t)
	c := client(t, srv)
	ctx := t.Context()

	loose := client(t, srv, help.WithHTTPClient(checkedAnswers(t, srv.BaseURL())))

	_, err := loose.RequestCode(ctx, "nope")
	if e := apiErr(t, err, help.CodeInvalid, http.StatusUnprocessableEntity); e.Fields["email"] == "" {
		t.Fatalf("no address %+v", e)
	}

	first := ""

	for i := range 5 {
		if _, err := c.RequestCode(ctx, "lara@example.test"); err != nil {
			t.Fatalf("code %d: %v", i+1, err)
		}

		if i == 0 {
			first = srv.LastCode("lara@example.test")
		}
	}

	_, err = c.RequestCode(ctx, "lara@example.test")
	if e := apiErr(t, err, help.CodeTooMany, http.StatusTooManyRequests); e.RetryAfter != time.Hour || !help.IsTooMany(err) {
		t.Fatalf("a sixth code %+v", e)
	}

	if first != srv.LastCode("lara@example.test") {
		_, err = c.SignIn(ctx, "lara@example.test", first)
		apiErr(t, err, help.CodeCode, http.StatusUnprocessableEntity)
	}

	srv.Change(func(s *helptest.Server) { s.Now = func() time.Time { return time.Now().Add(16 * time.Minute) } })

	_, err = c.SignIn(ctx, "lara@example.test", srv.LastCode("lara@example.test"))
	apiErr(t, err, help.CodeCode, http.StatusUnprocessableEntity)

	srv.Change(func(s *helptest.Server) { s.Now = time.Now; s.MembersLimit = len(helptest.Members) })

	if _, err = c.RequestCode(ctx, "ida@example.test"); err != nil {
		t.Fatal(err)
	}

	_, err = c.SignIn(ctx, "ida@example.test", srv.LastCode("ida@example.test"))
	apiErr(t, err, help.CodeMembersLimit, http.StatusForbidden)

	// A member already is one.
	if session, _ := signIn(t, srv, c, "emma@clarkedesign.test"); session.New || session.Member.Name != "Emma Clarke" {
		t.Fatalf("Emma %+v", session)
	}
}

// pngOf is a PNG of width by height.
func pngOf(t *testing.T, width, height int) []byte {
	t.Helper()

	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}

	return b.Bytes()
}

// A member's image, in the text of a question, at its signed address.
func TestImages(t *testing.T) {
	srv := server(t)
	c := client(t, srv)
	_, lara := signIn(t, srv, c, "lara@example.test")

	img, err := c.UploadImage(lara, `C:\shots\screen [1].png`, "", pngOf(t, 32, 24))
	if err != nil || img.Name != "screen 1" || img.Markdown != "![screen 1](image:"+img.ID+")" {
		t.Fatalf("image %+v, %v", img, err)
	}

	_, err = c.UploadImage(lara, "x.png", "image/png", []byte("<svg onload=alert(1)>"))
	if e := apiErr(t, err, help.CodeInvalid, http.StatusUnprocessableEntity); e.Fields["image"] == "" {
		t.Fatalf("not an image %+v", e)
	}

	_, err = c.UploadImage(lara, "big.png", "image/png", append(pngOf(t, 1, 1), make([]byte, helptest.MaxImageBytes)...))
	apiErr(t, err, help.CodeTooLarge, http.StatusRequestEntityTooLarge)

	asked, err := c.Ask(lara, help.NewQuestion{Title: "Where is the button to export?", Body: "I see this:\n\n" + img.Markdown})
	if err != nil || asked.Excerpt != "I see this: screen 1" {
		t.Fatalf("asked %+v, %v", asked, err)
	}

	q, err := c.Question(lara, asked.Number, nil)
	if err != nil || len(q.Images) != 1 || q.Images[0].ID != img.ID || q.Images[0].Width != 32 || q.Images[0].Height != 24 ||
		!strings.Contains(q.HTML, `<img src="`+strings.ReplaceAll(q.Images[0].URL, "&", "&amp;")+`" alt="screen 1"`) {
		t.Fatalf("the question's image %+v, %v", q, err)
	}

	// The address needs no key.
	resp, err := checked(t, srv.BaseURL()).Get(q.Images[0].URL)
	if err != nil {
		t.Fatal(err)
	}

	data, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()

	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/png" ||
		!bytes.HasPrefix(data, []byte("\x89PNG")) {
		t.Fatalf("the image: %d %v", resp.StatusCode, resp.Header)
	}

	if resp, err = checked(t, srv.BaseURL()).Get(srv.BaseURL() + "/images/" + img.ID + "?t=wrong"); err != nil ||
		resp.StatusCode != http.StatusNotFound {
		t.Fatalf("a wrong address: %v", err)
	}

	_ = resp.Body.Close()

	if _, err = c.UploadImage(t.Context(), "x", "", nil); !errors.Is(err, help.ErrNoSession) {
		t.Fatalf("no session: %v", err)
	}
}

// origin is an http.RoundTripper that sends the requests as a browser on
// a site.
type origin struct {
	site string
	next http.RoundTripper
}

func (o origin) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Origin", o.site)

	return o.next.RoundTrip(r)
}

// The key, the site it comes from, the session, and the team's state let
// a request in, or not.
func TestTheKeyAndTheTeam(t *testing.T) {
	srv := server(t)
	ctx := t.Context()
	checking := checked(t, srv.BaseURL())

	wrong, _ := help.New("help_sk_wrong", help.WithBaseURL(srv.BaseURL()), help.WithHTTPClient(checking))
	_, err := wrong.Site(help.WithLanguage(ctx, "it"))

	if e := apiErr(t, err, help.CodeBadKey, http.StatusUnauthorized); !strings.HasPrefix(e.Message, "La chiave non è giusta") {
		t.Fatalf("a wrong key in Italian %+v", e)
	}

	public, _ := help.New(helptest.PublicKey, help.WithBaseURL(srv.BaseURL()), help.WithHTTPClient(checking))
	_, err = public.Site(ctx)
	apiErr(t, err, help.CodeOrigin, http.StatusForbidden)

	browser := &http.Client{Transport: origin{site: "https://www.savage-software.test", next: checking.Transport}}

	public, _ = help.New(helptest.PublicKey, help.WithBaseURL(srv.BaseURL()), help.WithHTTPClient(browser))
	if _, err = public.Site(ctx); err != nil {
		t.Fatalf("a public key from the team's site: %v", err)
	}

	secret, _ := help.New(helptest.SecretKey, help.WithBaseURL(srv.BaseURL()), help.WithHTTPClient(browser))
	_, err = secret.Site(ctx)
	apiErr(t, err, help.CodeSecretInBrowser, http.StatusForbidden)

	c := client(t, srv)

	_, err = c.Questions(help.WithSession(ctx, "ended"), help.ListQuery{})
	apiErr(t, err, help.CodeSignedOut, http.StatusUnauthorized)

	// The Help itself goes without the session, so an ended one is no matter.
	if _, err = c.Site(help.WithSession(ctx, "ended")); err != nil {
		t.Fatalf("the site with an ended session: %v", err)
	}

	refusals := []struct {
		change func(*helptest.Server)
		code   string
		status int
	}{
		{func(s *helptest.Server) { s.Ended = true }, help.CodeEnded, http.StatusForbidden},
		{func(s *helptest.Server) { s.Failing = true }, help.CodeServerError, http.StatusInternalServerError},
		{func(s *helptest.Server) { s.TooMany = true }, help.CodeTooMany, http.StatusTooManyRequests},
	}

	for _, refusal := range refusals {
		srv.Change(func(s *helptest.Server) { s.Ended, s.Failing, s.TooMany = false, false, false })
		srv.Change(refusal.change)

		_, err = c.Site(ctx)
		e := apiErr(t, err, refusal.code, refusal.status)

		if refusal.code == help.CodeTooMany && (e.RetryAfter != time.Minute || !help.IsTooMany(err)) {
			t.Fatalf("too many: wait %v", e.RetryAfter)
		}
	}
}

// What Help does not understand is bad_json, a sort it does not know
// invalid, and a member's request without one sign_in; the client never
// sends those, so the test does.
func TestWhatTheClientNeverSends(t *testing.T) {
	srv := server(t)

	requests := []struct {
		method, path, body, code string
		status                   int
	}{
		{http.MethodPost, "/members/code", "{", help.CodeBadJSON, http.StatusBadRequest},
		{http.MethodPost, "/members/code", `{"email":"a@b.test","name":"x"}`, help.CodeBadJSON, http.StatusBadRequest},
		{http.MethodGet, "/questions?sort=oldest", "", help.CodeInvalid, http.StatusUnprocessableEntity},
		{http.MethodGet, "/questions?mine=1", "", help.CodeSignIn, http.StatusUnauthorized},
		{http.MethodPost, "/questions/2/follow", "", help.CodeSignIn, http.StatusUnauthorized},
	}

	for _, req := range requests {
		r, _ := http.NewRequestWithContext(t.Context(), req.method, srv.BaseURL()+req.path, strings.NewReader(req.body))
		r.Header.Set("Authorization", "Bearer "+helptest.SecretKey)
		r.Header.Set("Content-Type", "application/json")

		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}

		answer, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()

		path, _, _ := strings.Cut(req.path, "?")
		checkContract(t, r.Method, path, resp.StatusCode, resp.Header, string(answer))

		var e help.Error
		if resp.StatusCode != req.status || json.Unmarshal(answer, &e) != nil || e.Code != req.code {
			t.Errorf("%s %s %s: %d %s", req.method, req.path, req.body, resp.StatusCode, answer)
		}
	}
}

// The client sends its key, its name, the language and the member's
// session in the headers, the session only where the contract has it, and
// nowhere else.
func TestTheHeaders(t *testing.T) {
	var got []*http.Request

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		r.Body = io.NopCloser(bytes.NewReader(body))
		got = append(got, r)

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"on":true,"questions":[]}`))
	}))
	defer srv.Close()

	c, _ := help.New(helptest.SecretKey, help.WithBaseURL(srv.URL+"/api/v1/"), help.WithUserAgent("site/2"),
		help.WithDefaultLanguage("en"))
	ctx := help.WithSession(help.WithLanguage(t.Context(), "it"), "session-1")

	_, _ = c.Site(ctx)
	_, _ = c.Questions(ctx, help.ListQuery{Sort: help.SortPopular, Query: "bon scannen", Tag: "bonnen", Page: 2, Mine: true})
	_, _ = c.ToggleHelpful(help.WithSession(t.Context(), "session-2"), 3, "a/b")
	_, _ = c.RequestCode(ctx, "lara@example.test")
	_, _ = c.UploadImage(ctx, "shot", "", []byte("GIF89a"))
	_ = c.Report(ctx, 4, "", "Spam.")

	if len(got) != 6 {
		t.Fatalf("%d requests", len(got))
	}

	site := got[0]
	if site.URL.Path != "/api/v1/site" || site.Header.Get("Authorization") != "Bearer "+helptest.SecretKey ||
		site.Header.Get("Accept-Language") != "it" || site.Header.Get("User-Agent") != "site/2 toolbox-help-go/"+help.Version ||
		site.Header.Get(help.MemberHeader) != "" || site.Header.Get("Content-Type") != "" {
		t.Fatalf("site %s %v", site.URL, site.Header)
	}

	if r := got[1]; r.URL.Path != "/api/v1/questions" || r.Header.Get(help.MemberHeader) != "session-1" ||
		r.URL.RawQuery != "mine=1&page=2&q=bon+scannen&sort=popular&tag=bonnen" {
		t.Fatalf("questions %s %v", r.URL, r.Header)
	}

	if r := got[2]; r.Method != http.MethodPost || r.URL.EscapedPath() != "/api/v1/questions/3/answers/a%2Fb/helpful" ||
		r.Header.Get(help.MemberHeader) != "session-2" || r.Header.Get("Accept-Language") != "en" || r.ContentLength > 0 {
		t.Fatalf("helpful %s %v", r.URL.EscapedPath(), r.Header)
	}

	if r := got[3]; r.Header.Get(help.MemberHeader) != "" || r.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("code %v", r.Header)
	}

	if r := got[4]; r.URL.RawQuery != "name=shot" || r.Header.Get("Content-Type") != "image/gif" {
		t.Fatalf("upload %s %v", r.URL, r.Header)
	}

	if body, _ := io.ReadAll(got[5].Body); string(body) != `{"reason":"Spam."}` {
		t.Fatalf("report %s", body)
	}
}

// An answer that is no JSON of the API still becomes an Error, with the
// wait of Retry-After.
func TestErrorsThatAreNotJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "60")
		http.Error(w, "slow down", http.StatusTooManyRequests)
	}))
	defer srv.Close()

	c, _ := help.New(helptest.SecretKey, help.WithBaseURL(srv.URL))

	_, err := c.Site(t.Context())

	var e *help.Error
	if !errors.As(err, &e) || e.Status != http.StatusTooManyRequests || e.RetryAfter != time.Minute ||
		e.Message != "slow down" || e.Code != "" || !strings.Contains(e.Error(), "429") {
		t.Fatalf("not JSON: %#v", err)
	}
}

// The visitor goes with a secret key only, as an address and nothing else.
func TestVisitor(t *testing.T) {
	var got []string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Values(help.VisitorHeader)

		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, "{}")
	}))
	t.Cleanup(srv.Close)

	for _, c := range []struct{ key, address, want string }{
		{"help_sk_test", "203.0.113.7", "203.0.113.7"},
		{"help_sk_test", "203.0.113.7:51234", "203.0.113.7"},
		{"help_sk_test", "::ffff:203.0.113.7", "203.0.113.7"},
		{"help_sk_test", "[2001:db8::1]:443", "2001:db8::1"},
		{"help_sk_test", "unknown", ""},
		{"help_sk_test", "203.0.113.7, 10.0.0.1", ""},
		{"help_sk_test", "", ""},
		{"help_pk_test", "203.0.113.7", ""},
	} {
		client, err := help.New(c.key, help.WithBaseURL(srv.URL))
		if err != nil {
			t.Fatal(err)
		}

		if _, err := client.Site(help.WithVisitor(t.Context(), c.address)); err != nil {
			t.Fatal(err)
		}

		if strings.Join(got, "|") != c.want {
			t.Errorf("%.7s, %q: %q, want %q", c.key, c.address, got, c.want)
		}
	}
}
