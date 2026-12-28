// Package helptest is a Help in memory with its API, to test a site or app
// without a network. Its Help is Savage Software's own: five categories,
// seven tags, seven members and ten questions, nine of them public, five
// of those solved. Members sign in with a code as in Help: the code is
// not mailed, LastCode reads it. It asks, answers and marks as Help does:
// a member's question is private until the team makes it public
// (Publish), and only its asker sees it. Its answers follow the same
// contract (openapi.json) as Help's, with messages in nl, en and it.
//
//	srv := helptest.New()
//	defer srv.Close()
//
//	client := srv.Client()
//	_, _ = client.RequestCode(ctx, "lara@example.test")
//	session, _ := client.SignIn(ctx, "lara@example.test", srv.LastCode("lara@example.test"))
//	asked, _ := client.Ask(help.WithSession(ctx, session.Session), help.NewQuestion{Title: "How do I export?", Body: "…"})
package helptest

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	help "github.com/savage-software-com/toolbox-help-go"
)

// The keys of the team of a Server: made up, for tests only.
const (
	SecretKey = "help_sk_test_00000000000000000000000000000000" //nolint:gosec // not a real key
	PublicKey = "help_pk_test_00000000000000000000000000000000"
)

// The limits of a Server, as Help's.
const (
	// PageSize is how many questions a page of the list has.
	PageSize = 20
	// MaxImageBytes is the largest image a member may send.
	MaxImageBytes = 10 << 20
	// CodesPerHour is how many codes an address gets an hour.
	CodesPerHour = 5
	// CodeFor is how long a code works.
	CodeFor = 15 * time.Minute
	// SessionFor is how long a session lasts.
	SessionFor = 30 * 24 * time.Hour
)

// Server is a Help in memory. Change its fields before the first request,
// or later with Change.
type Server struct {
	*httptest.Server

	// Site is the team's Help; the counts of its labels are counted per
	// request.
	Site help.Site
	// Origins are the sites the public key works from.
	Origins []string
	// MembersLimit is the most members the Help has; 0 for no limit
	// (CodeMembersLimit).
	MembersLimit int
	// Ended has the team's access to Help ended (CodeEnded).
	Ended bool
	// TooMany has every request refused as too many (CodeTooMany).
	TooMany bool
	// Failing has every request fail inside (CodeServerError).
	Failing bool
	// Now is the time of the Server.
	Now func() time.Time

	mu        sync.Mutex
	questions []*question
	members   map[string]*member // e-mail address → member
	sessions  map[string]string  // session → e-mail address
	codes     map[string][]*code // e-mail address → its codes, the last last
	images    map[string]*picture
	reports   []Report
	next      int
}

// question is a question of the Help, with its answers.
type question struct {
	number          int
	title, body     string
	language        string
	group           int // the questions that say the same (Translate); 0 for none
	category        string
	tags            []string
	author, name    string // the asker's key, and the name they go by
	public, pinned  bool
	accepted        string
	views           int
	same, follows   map[string]bool
	answers         []*answer
	created, active time.Time
}

// answer is an answer to a question.
type answer struct {
	id           string
	body         string
	author, name string
	helpful      map[string]bool
	created      time.Time
}

// member is a customer of the team signed in to its Help.
type member struct {
	email, name string
}

// key is the member as a voter.
func (m *member) key() string { return "member:" + m.email }

// teamKey is the team as a voter and an author.
const teamKey = "team"

// code is a code mailed to sign in with.
type code struct {
	digits   string
	made     time.Time
	tries    int
	finished bool
}

// picture is an image a member sent.
type picture struct {
	id, name, kind string
	data           []byte
	width, height  int
	uploader       string
	token          string
	question       int // 0 until a text with it is placed
}

// Report is a report of a question, or of one of its answers, to the team.
type Report struct {
	Number int
	// Answer is the answer's ID; "" for the question itself.
	Answer string
	Reason string
	// By is the e-mail address of the member who reported it.
	By string
}

// New is a Server that is running, with Savage Software's Help; Close it
// at the end.
func New() *Server {
	s := &Server{
		Site: help.Site{
			Name: "Savage Software", Intro: "Vragen over Flow, Agenda, Shop en de rest van de toolbox. Zoek eerst of " +
				"iemand je vraag al stelde; een nieuwe vraag ziet eerst alleen ons team.",
			ContactEmail: "support@savage-software.test", URL: "https://www.savage-software.test/nl/help",
		},
		Origins: []string{"https://www.savage-software.test"}, Now: time.Now, members: map[string]*member{},
		sessions: map[string]string{}, codes: map[string][]*code{}, images: map[string]*picture{},
	}

	s.seed(time.Now())
	s.Server = httptest.NewServer(s.routes())

	return s
}

// BaseURL is the address of the API, for help.WithBaseURL.
func (s *Server) BaseURL() string { return s.URL + "/api/v1" }

// Client is a client of the Server with its secret key.
func (s *Server) Client(options ...help.Option) *help.Client {
	c, err := help.New(SecretKey, append([]help.Option{help.WithBaseURL(s.BaseURL())}, options...)...)
	if err != nil {
		panic(err)
	}

	return c
}

// Change changes the Server's fields while it answers requests.
func (s *Server) Change(change func(*Server)) {
	s.mu.Lock()
	defer s.mu.Unlock()

	change(s)
}

// LastCode is the last code "mailed" to email, or "" when there is none.
func (s *Server) LastCode(email string) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	email, _ = normalEmail(email)
	if list := s.codes[email]; len(list) > 0 {
		return list[len(list)-1].digits
	}

	return ""
}

// Publish makes the question number public, as the team does in Help;
// false when there is no such question.
func (s *Server) Publish(number int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	q := s.question(number)
	if q != nil {
		q.public = true
	}

	return q != nil
}

// Translate joins the questions numbers as the same question in other
// languages, as the team does in Help; false when one is not there.
func (s *Server) Translate(numbers ...int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, number := range numbers {
		if s.question(number) == nil {
			return false
		}
	}

	for _, number := range numbers {
		s.question(number).group = numbers[0]
	}

	return true
}

// TeamAnswer answers the question number as the team does in Help, and is
// the answer's ID; "" when there is no such question.
func (s *Server) TeamAnswer(number int, body string) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	q := s.question(number)
	if q == nil {
		return ""
	}

	return s.addAnswer(q, body, teamKey, s.Site.Name, s.Now()).id
}

// Reports are the reports members made, in order.
func (s *Server) Reports() []Report {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.reports)
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	api := "/api/v1"

	mux.HandleFunc("GET "+api+"/site", s.key(s.site))
	mux.HandleFunc("GET "+api+"/questions", s.key(s.list))
	mux.HandleFunc("POST "+api+"/questions", s.key(s.signedIn(s.ask)))
	mux.HandleFunc("GET "+api+"/questions/{number}", s.key(s.full))
	mux.HandleFunc("POST "+api+"/questions/{number}/answers", s.key(s.signedIn(s.answer)))
	mux.HandleFunc("POST "+api+"/questions/{number}/same", s.key(s.signedIn(s.same)))
	mux.HandleFunc("POST "+api+"/questions/{number}/follow", s.key(s.signedIn(s.follow)))
	mux.HandleFunc("POST "+api+"/questions/{number}/accept", s.key(s.signedIn(s.accept)))
	mux.HandleFunc("POST "+api+"/questions/{number}/report", s.key(s.signedIn(s.report)))
	mux.HandleFunc("POST "+api+"/questions/{number}/answers/{id}/helpful", s.key(s.signedIn(s.helpful)))
	mux.HandleFunc("POST "+api+"/members/code", s.key(s.requestCode))
	mux.HandleFunc("POST "+api+"/members/session", s.key(s.signIn))
	mux.HandleFunc("DELETE "+api+"/members/session", s.key(s.signedIn(s.signOut)))
	mux.HandleFunc("GET "+api+"/members/me", s.key(s.signedIn(s.me)))
	mux.HandleFunc("PUT "+api+"/members/me", s.key(s.signedIn(s.setName)))
	mux.HandleFunc("POST "+api+"/images", s.key(s.signedIn(s.upload)))
	mux.HandleFunc("GET "+api+"/images/{id}", s.serveImage)

	return mux
}

// visit is who a request is for, in which language: a member, or a
// visitor (member nil).
type visit struct {
	l      string
	member *member
	token  string
}

// key is the visitor as a voter, "" for someone not signed in.
func (v visit) key() string {
	if v.member == nil {
		return ""
	}

	return v.member.key()
}

// key lets a request in with a key of the team, as Help does; a session
// in Help-Member signs the member in.
func (s *Server) key(next func(http.ResponseWriter, *http.Request, visit)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()

		key, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		key = strings.TrimSpace(key)
		origin := r.Header.Get("Origin")
		v := visit{l: language(r)}

		switch {
		case s.TooMany:
			w.Header().Set("Retry-After", "60")
			problem(
				w,
				http.StatusTooManyRequests,
				help.CodeTooMany,
				t(v.l, "Te veel verzoeken; probeer het over een minuut opnieuw."),
			)
		case key != SecretKey && key != PublicKey:
			problem(w, http.StatusUnauthorized, help.CodeBadKey,
				t(v.l, "De sleutel klopt niet, of is ingetrokken. Stuur hem mee als Authorization: Bearer …"))
		case key == SecretKey && origin != "":
			problem(w, http.StatusForbidden, help.CodeSecretInBrowser,
				t(v.l, "Een geheime sleutel hoort op een server, nooit in een browser. Trek hem in en maak een nieuwe."))
		case key == PublicKey && !slices.Contains(s.Origins, origin):
			problem(w, http.StatusForbidden, help.CodeOrigin, t(
				v.l,
				"Deze openbare sleutel werkt alleen vanaf de sites van het team. Zet de site erbij bij Instellingen › Op je eigen site.",
			))
		case s.Ended:
			problem(w, http.StatusForbidden, help.CodeEnded, t(v.l, "De toegang van dit team tot Help is beëindigd."))
		case s.Failing:
			problem(w, http.StatusInternalServerError, help.CodeServerError,
				fmt.Sprintf(t(v.l, "Er ging iets mis bij het verwerken (%s). Probeer het later opnieuw."), "test-request"))
		default:
			if key == PublicKey {
				w.Header().Set("Access-Control-Allow-Origin", origin)
			}

			if !s.withSession(w, r, &v) {
				return
			}

			next(w, r, v)
		}
	}
}

// withSession signs in the member of the session in Help-Member, if any; false
// when the session ended, and it answered.
func (s *Server) withSession(w http.ResponseWriter, r *http.Request, v *visit) bool {
	token := strings.TrimSpace(r.Header.Get(help.MemberHeader))
	if token == "" {
		return true
	}

	email, ok := s.sessions[token]
	if !ok {
		problem(w, http.StatusUnauthorized, help.CodeSignedOut, t(v.l, "Je bent niet meer ingelogd. Vraag een nieuwe code."))

		return false
	}

	v.member, v.token = s.members[email], token

	return true
}

// signedIn lets a request in only with a member signed in.
func (s *Server) signedIn(next func(http.ResponseWriter, *http.Request, visit)) func(http.ResponseWriter, *http.Request, visit) {
	return func(w http.ResponseWriter, r *http.Request, v visit) {
		if v.member == nil {
			problem(w, http.StatusUnauthorized, help.CodeSignIn,
				t(v.l, "Log eerst in met een code per mail; stuur de sessie mee als Help-Member."))

			return
		}

		next(w, r, v)
	}
}

// language is the language a request asks for: lang, then
// Accept-Language, otherwise Dutch. Any language a team can choose, such as
// da, is one; the messages are in Dutch when it is not en or it.
func language(r *http.Request) string {
	known := func(l string) bool {
		return len(l) >= 2 && len(l) <= 3 && strings.Trim(l, "abcdefghijklmnopqrstuvwxyz") == ""
	}

	if l := r.URL.Query().Get("lang"); known(l) {
		return l
	}

	for _, tag := range strings.Split(r.Header.Get("Accept-Language"), ",") {
		tag, _, _ = strings.Cut(strings.TrimSpace(tag), ";")
		tag, _, _ = strings.Cut(strings.ToLower(tag), "-")

		if known(tag) {
			return tag
		}
	}

	return "nl"
}

// problem answers with an error of the API.
func problem(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, help.Error{Code: code, Message: message})
}

// invalid answers what is wrong per field.
func invalid(w http.ResponseWriter, l string, fields map[string]string) {
	writeJSON(w, http.StatusUnprocessableEntity, help.Error{
		Code: help.CodeInvalid, Message: t(l, "Niet alles klopt; zie per veld."), Fields: fields,
	})
}

// notFound answers that there is no such question or answer, or not for
// this visitor.
func notFound(w http.ResponseWriter, l string) {
	problem(w, http.StatusNotFound, help.CodeNotFound, t(l, "Deze vraag bestaat niet, of je mag hem niet zien."))
}

// forbidden answers that the member may not do this.
func forbidden(w http.ResponseWriter, l string) {
	problem(w, http.StatusForbidden, help.CodeForbidden, t(l, "Dit mag je hier niet."))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// readJSON reads the body into v, or answers 400.
func readJSON(w http.ResponseWriter, r *http.Request, l string, v any) bool {
	decoder := json.NewDecoder(io.LimitReader(r.Body, 64<<10))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(v); err != nil {
		problem(w, http.StatusBadRequest, help.CodeBadJSON,
			t(l, "De gegevens zijn geen geldige JSON, of hebben velden die de API niet kent."))

		return false
	}

	return true
}

// random is a random text of n bytes, in hex.
func random(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)

	return hex.EncodeToString(b)
}

// digits is a code of six digits.
func digits() string {
	n, _ := rand.Int(rand.Reader, big.NewInt(1_000_000))

	return fmt.Sprintf("%06d", n.Int64())
}

// id is a new ID with prefix.
func (s *Server) id(prefix string) string {
	s.next++

	return prefix + "_" + strconv.Itoa(s.next)
}

// question is the question number, or nil.
func (s *Server) question(number int) *question {
	for _, q := range s.questions {
		if q.number == number {
			return q
		}
	}

	return nil
}

// messages are the Server's messages in English and Italian; Dutch, Help's
// own language, is the key.
var messages = map[string][2]string{
	"Te veel verzoeken; probeer het over een minuut opnieuw.": {
		"Too many requests; try again in a minute.",
		"Troppe richieste; riprova tra un minuto.",
	},
	"De sleutel klopt niet, of is ingetrokken. Stuur hem mee als Authorization: Bearer …": {
		"The key is wrong, or revoked. Send it as Authorization: Bearer …",
		"La chiave non è giusta, o è stata revocata. Inviala come Authorization: Bearer …",
	},
	"Een geheime sleutel hoort op een server, nooit in een browser. Trek hem in en maak een nieuwe.": {
		"A secret key belongs on a server, never in a browser. Revoke it and make a new one.",
		"Una chiave segreta va su un server, mai in un browser. Revocala e creane una nuova.",
	},
	"Deze openbare sleutel werkt alleen vanaf de sites van het team. Zet de site erbij bij Instellingen › Op je eigen site.": {
		"This public key only works from the team's sites. Add the site under Settings › On your own site.",
		"Questa chiave pubblica funziona solo dai siti del team. Aggiungi il sito in Impostazioni › Sul tuo sito.",
	},
	"De toegang van dit team tot Help is beëindigd.": {
		"This team's access to Help has ended.",
		"L'accesso di questo team a Help è terminato.",
	},
	"Er ging iets mis bij het verwerken (%s). Probeer het later opnieuw.": {
		"Something went wrong processing this (%s). Try again later.",
		"Qualcosa è andato storto nell'elaborazione (%s). Riprova più tardi.",
	},
	"Je bent niet meer ingelogd. Vraag een nieuwe code.": {
		"You are no longer signed in. Ask for a new code.",
		"Non sei più connesso. Chiedi un nuovo codice.",
	},
	"Log eerst in met een code per mail; stuur de sessie mee als Help-Member.": {
		"Sign in first with a code by mail; send the session as Help-Member.",
		"Accedi prima con un codice via email; invia la sessione come Help-Member.",
	},
	"De gegevens zijn geen geldige JSON, of hebben velden die de API niet kent.": {
		"The data is not valid JSON, or has fields the API does not know.",
		"I dati non sono JSON valido, o hanno campi che l'API non conosce.",
	},
	"Niet alles klopt; zie per veld.": {
		"Not everything is right; see each field.",
		"Non è tutto giusto; vedi ogni campo.",
	},
	"Deze vraag bestaat niet, of je mag hem niet zien.": {
		"This question does not exist, or you may not see it.",
		"Questa domanda non esiste, o non puoi vederla.",
	},
	"Dit mag je hier niet.":            {"You may not do this here.", "Qui non puoi farlo."},
	"Vul dit in.":                      {"Fill this in.", "Compila questo campo."},
	"Hooguit %d tekens.":               {"At most %d characters.", "Al massimo %d caratteri."},
	"Hooguit %d tags.":                 {"At most %d tags.", "Al massimo %d tag."},
	"Kies een categorie uit de lijst.": {"Choose a category from the list.", "Scegli una categoria dall'elenco."},
	"Minstens %d tekens: stel je vraag in een zin.": {
		"At least %d characters: ask your question in a sentence.",
		"Almeno %d caratteri: fai la tua domanda in una frase.",
	},
	"Een e-mailadres zoals naam@bedrijf.nl.": {
		"An email address such as name@company.com.",
		"Un indirizzo email come nome@azienda.it.",
	},
	"Als dit adres klopt, staat er een code in je mail. Hij werkt een kwartier.": {
		"If this address is right, a code is in your mail. It works for a quarter of an hour.",
		"Se l'indirizzo è giusto, trovi un codice nella tua email. Vale un quarto d'ora.",
	},
	"Er zijn al vijf codes naar dit adres gestuurd. Kijk in je mail, of probeer het over een uur opnieuw.": {
		"Five codes have already been sent to this address. Check your mail, or try again in an hour.",
		"Sono già stati inviati cinque codici a questo indirizzo. Controlla la posta, o riprova tra un'ora.",
	},
	"Deze code klopt niet, of is verlopen. Kijk of je de laatste code gebruikt, of vraag een nieuwe.": {
		"This code is wrong or has expired. Check that you use the latest code, or ask for a new one.",
		"Questo codice non è corretto o è scaduto. Controlla di usare l'ultimo codice, oppure chiedine uno nuovo.",
	},
	"Deze code klopt niet, of is verlopen.": {
		"This code is wrong, or has expired.",
		"Questo codice non è giusto, o è scaduto.",
	},
	"Deze Help heeft het grootste aantal leden van zijn pakket bereikt. Laat het team het weten via het contactadres.": {
		"This Help has reached the most members its package allows. Let the team know through the contact address.",
		"Questo Help ha raggiunto il numero massimo di membri del suo pacchetto. Avvisa il team tramite l'indirizzo di contatto.",
	},
	"Een afbeelding mag hooguit %d MB zijn.": {
		"An image can be at most %d MB.",
		"Un'immagine può essere al massimo di %d MB.",
	},
	"Kies een afbeelding: PNG, JPEG, WebP of GIF.": {
		"Choose an image: PNG, JPEG, WebP or GIF.",
		"Scegli un'immagine: PNG, JPEG, WebP o GIF.",
	},
}

// t is message in the language l.
func t(l, message string) string {
	m, ok := messages[message]

	switch {
	case !ok:
		return message
	case l == "en":
		return m[0]
	case l == "it":
		return m[1]
	}

	return message
}
