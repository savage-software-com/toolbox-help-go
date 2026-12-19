package helptest

import (
	"strings"
	"time"

	help "github.com/savage-software-com/toolbox-help-go"
)

// Members are the members of a Server at first, by e-mail address, with
// the names they go by.
var Members = map[string]string{
	"marieke@vosinterieur.test":    "Marieke Vos",
	"pieter@deboerbouw.test":       "Pieter de Boer",
	"johan@smitadvies.test":        "Johan Smit",
	"lotte@studiomeijer.test":      "Lotte Meijer",
	"ricardo@kapsalonbianchi.test": "Ricardo Bianchi",
	"emma@clarkedesign.test":       "Emma Clarke",
	"giulia@agriturismosanna.test": "Giulia Sanna",
}

// seeded is a question of the Help at first, with its answers.
type seeded struct {
	title, body, category string
	tags                  []string
	// by is the first name of the member who asks; "" for the team.
	by       string
	language string
	public   bool
	pinned   bool
	age      time.Duration
	views    int
	same     []string
	answers  []seededAnswer
	// accepted is the index of the accepted answer, or -1.
	accepted int
}

// seededAnswer is an answer of the Help at first: by a member, or the
// team when by is "".
type seededAnswer struct {
	by      string
	body    string
	after   time.Duration
	helpful []string
}

// seed fills the Help as Savage Software's is, with the questions asked
// at their ages before now.
func (s *Server) seed(now time.Time) {
	for _, name := range []string{"Flow", "Agenda", "Shop", "Account", "Connect"} {
		s.Site.Categories = append(s.Site.Categories, help.Label{Slug: slug(name, 80), Name: name})
	}

	for _, name := range []string{"Banktermijnen", "Bonnen", "Peppol", "Filters", "Afspraken", "Facturen", "Tweede stap"} {
		s.Site.Tags = append(s.Site.Tags, help.Label{Slug: slug(name, 80), Name: name})
	}

	byName := map[string]*member{}

	for email, name := range Members {
		m := &member{email: email, name: name}
		s.members[email] = m
		byName[strings.ToLower(strings.Fields(name)[0])] = m
	}

	key := func(first string) (string, string) {
		if m := byName[first]; m != nil {
			return m.key(), m.name
		}

		return teamKey, s.Site.Name
	}

	for _, sq := range savageQuestions() {
		asked := now.Add(-sq.age)
		author, name := key(sq.by)
		q := &question{
			number: len(s.questions) + 1, title: sq.title, body: sq.body, language: sq.language, category: slug(sq.category, 80),
			author: author, name: name, public: sq.public, pinned: sq.pinned, views: sq.views, same: map[string]bool{},
			follows: map[string]bool{author: true}, created: asked, active: asked,
		}

		if q.language == "" {
			q.language = "nl"
		}

		for _, tag := range sq.tags {
			q.tags = append(q.tags, slug(tag, 80))
		}

		for _, first := range sq.same {
			voter, _ := key(first)
			q.same[voter], q.follows[voter] = true, true
		}

		for i, sa := range sq.answers {
			by, name := key(sa.by)
			a := s.addAnswer(q, sa.body, by, name, asked.Add(sa.after))

			for _, first := range sa.helpful {
				voter, _ := key(first)
				a.helpful[voter] = true
			}

			if i == sq.accepted {
				q.accepted = a.id
			}
		}

		s.questions = append(s.questions, q)
	}
}

const (
	hour = time.Hour
	day  = 24 * time.Hour
)

// savageQuestions are the questions Savage Software had itself with the
// toolbox, in the words of a customer.
func savageQuestions() []seeded {
	return []seeded{
		{
			title: "Kan ik een bon scannen met mijn telefoon?", category: "Flow", tags: []string{"Bonnen"}, public: true,
			pinned: true, age: 20 * day, views: 214, same: []string{"marieke", "pieter", "lotte", "ricardo"},
			body: "We krijgen veel bonnetjes van de bouwmarkt en de tankstation. Moet ik die thuis inscannen, of kan " +
				"het ook meteen met de telefoon als ik nog bij de kassa sta?",
			answers: []seededAnswer{{after: 2 * hour, helpful: []string{"marieke", "lotte"}, body: "Ja. Open Flow op je " +
				"telefoon, ga naar Inkopen en kies «Bon scannen». Maak een foto van de hele bon, met de randen erbij.\n\n" +
				"Flow leest de leverancier, de datum, de bedragen en de btw, en zet de inkoop als concept klaar."}},
			accepted: 0,
		},
		{
			title: "Hoe koppel ik een deelbetaling aan een inkoop?", category: "Flow", tags: []string{"Banktermijnen"},
			by: "marieke", public: true, age: 9 * day, views: 87, same: []string{"pieter", "johan", "lotte"},
			body: "We betalen onze leverancier van werkbladen in drie termijnen. In Flow staan de drie afschrijvingen " +
				"bij de bank, maar de inkoopfactuur van € 4.350 blijft op «open» staan. Hoe koppel ik de termijnen " +
				"aan één factuur?",
			answers: []seededAnswer{
				{after: 3 * hour, helpful: []string{"marieke", "johan", "lotte"}, body: "Open de bankregel van de " +
					"eerste termijn en kies «Koppelen». Kies de inkoopfactuur, ook al is het bedrag kleiner: Flow " +
					"vraagt dan of het een termijn is."},
				{by: "pieter", after: 26 * hour, helpful: []string{"marieke"}, body: "Bij ons stelde Flow de factuur " +
					"pas voor nadat de leverancier in Flow hetzelfde IBAN had als op het bankafschrift."},
			},
			accepted: 0,
		},
		{
			title: "Waarom komt mijn verkoopfactuur niet aan via Peppol?", category: "Flow", tags: []string{"Peppol", "Facturen"},
			by: "johan", public: true, age: 3 * day, views: 45, same: []string{"emma", "pieter"},
			body: "Ik heb een factuur verstuurd naar een gemeente, die alleen via Peppol wil ontvangen. In Flow staat " +
				"hij op «verstuurd», maar de gemeente zegt dat hij er niet is. Waar kan ik zien wat er misging?",
			answers: []seededAnswer{
				{after: 5 * hour, helpful: []string{"johan"}, body: "Open de factuur en kijk onder «Verzonden»: daar " +
					"staat wat het Peppol-netwerk terugmeldde. Meestal klopt het Peppol-ID van de ontvanger niet."},
				{by: "emma", after: 30 * hour, body: "@Johan Smit bij ons was het precies dat: de gemeente had een " +
					"ander ID dan op hun website stond."},
			},
			accepted: -1,
		},
		{
			title: "Hoe filter ik het bord op één persoon en een tag tegelijk?", category: "Agenda", tags: []string{"Filters"},
			by: "lotte", public: true, age: 6 * day, views: 52, same: []string{"ricardo"},
			body: "Op ons bord staan zo'n zeventig kaarten. Ik wil alleen de kaarten zien van Daan met de tag " +
				"«drukwerk». Kan dat, en kan ik dat filter bewaren?",
			answers: []seededAnswer{{after: 90 * time.Minute, helpful: []string{"lotte", "ricardo"}, body: "Ja. Kies " +
				"boven het bord «Filter», dan Daan bij Mensen en «drukwerk» bij Tags. De filters gelden samen."}},
			accepted: 0,
		},
		{
			title: "Kunnen klanten zelf een afspraak inplannen bij mij?", category: "Agenda", tags: []string{"Afspraken"},
			by: "ricardo", public: true, age: 5 * hour, views: 12, same: []string{"lotte"},
			body: "Ik heb een kapsalon met twee stoelen. Nu bellen klanten of sturen ze een appje. Kan een klant zelf " +
				"een tijd kiezen, zonder dat er twee mensen op dezelfde tijd komen?",
			accepted: -1,
		},
		{
			title: "Factuur 2026-0142 staat dubbel in Flow na het importeren", category: "Flow", tags: []string{"Facturen"},
			by: "marieke", age: 40 * time.Minute, views: 1,
			body: "Na het importeren van ons oude boekhoudpakket staat factuur 2026-0142 aan Bouwbedrijf Kramer twee " +
				"keer in Flow, met hetzelfde bedrag. Mag ik er één verwijderen, of gaat dan de nummering mis?",
			accepted: -1,
		},
		{
			title: "Wat gebeurt er met onze Google-koppeling als een collega het team verlaat?", category: "Connect",
			public: true, age: 12 * day, views: 64, same: []string{"pieter", "johan"},
			body: "Onze agenda in Google is gekoppeld via het account van een collega die binnenkort weggaat. Blijft " +
				"de koppeling werken, en hoe zetten we hem over naar een ander account?",
			answers: []seededAnswer{{after: hour, helpful: []string{"pieter", "johan"}, body: "Een koppeling van het " +
				"team blijft werken zolang het Google-account bestaat. Zet hem daarom eerst over: open Connect, kies " +
				"de koppeling en «Opnieuw koppelen» met het nieuwe account."}},
			accepted: 0,
		},
		{
			title: "Can I pay for Shop subscriptions with PayPal?", category: "Shop", by: "emma", language: "en",
			public: true, age: 2 * day, views: 23,
			body: "Some of my customers in the UK prefer PayPal over a card. Can they choose PayPal when they start " +
				"a subscription in my shop?",
			answers: []seededAnswer{{after: 4 * hour, helpful: []string{"emma"}, body: "Yes. Connect PayPal under Shop › " +
				"Settings › Payments, next to Stripe. Your customers then see both at checkout."}},
			accepted: 0,
		},
		{
			title: "Come cambio la lingua delle email che ricevono i miei clienti?", category: "Account", by: "giulia",
			language: "it", public: true, age: day, views: 8,
			body: "Il mio agriturismo ha clienti italiani e tedeschi. Le email delle prenotazioni arrivano in " +
				"olandese. Dove posso scegliere la lingua?",
			accepted: -1,
		},
		{
			title: "Hoe zet ik de tweede stap aan voor het hele team?", category: "Account", tags: []string{"Tweede stap"},
			by: "pieter", public: true, age: 15 * day, views: 39,
			body: "Ik wil dat iedereen in ons team met een code van de telefoon inlogt. Kan ik dat voor het hele " +
				"team aanzetten, of moet iedereen het zelf doen?",
			answers: []seededAnswer{{after: 6 * hour, body: "Iedereen zet het zelf aan bij Account › Mijn account › " +
				"Tweede stap. Als eigenaar zie je bij Team beheren wie het al aan heeft."}},
			accepted: -1,
		},
	}
}
