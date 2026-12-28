# toolbox-help-go

The Go client of the **API of Help**, the questions and answers tool of
the Savage Software Toolbox. With it a site's or app's server shows a
team's Help on the team's own site: the questions and their answers,
searching and filtering. Its customers sign in with a code by mail, and
then ask, answer, accept an answer and mark questions.

```sh
go get github.com/savage-software-com/toolbox-help-go
```

There is no other dependency than Go's standard library, from Go 1.24.
Clients for JavaScript and PHP follow the same contract (`openapi.json`):
toolbox-help-js and toolbox-help-php.

## Keys

A team makes its keys in Help (Instellingen › Op je eigen site). Help
shows a key once.

| Key | Begins with | Where | May |
| --- | --- | --- | --- |
| secret | `help_sk_` | on a server, never in a browser | everything |
| public | `help_pk_` | in a browser, only from the team's own sites | everything |

This client runs on a server, so give it the **secret key**, from the
environment, never from code. Help refuses a secret key that comes from a
browser; revoke such a key at once. No key sees a private question: only
its asker does, signed in.

## Questions

```go
client, err := help.New(os.Getenv("HELP_SECRET_KEY"))

// The Help: its name, introduction, categories and tags.
site, err := client.Site(ctx)

// A page of questions: new, popular, unanswered or solved, searched or
// filtered on a category's or tag's slug. 20 a page; list.More says
// whether there is another.
list, err := client.Questions(ctx, help.ListQuery{Sort: help.SortSolved, Query: "peppol", Category: "flow"})

// A question with its answers, the accepted one first. NoCount for a page
// the server renders again, so it is not counted as a view.
q, err := client.Question(ctx, list.Questions[0].Number, &help.QuestionQuery{NoCount: true})
fmt.Println(q.Title, q.HTML) // HTML is safe HTML Help wrote from the Markdown in Body
for _, a := range q.Replies {
	fmt.Println(a.Author, a.Accepted, a.HTML)
}
```

The first page of `SortNew` without a search or filter has the pinned
questions apart, in `list.Pinned`. `Ref` is the number and the title, for
the question's address on the team's site (`12-how-do-i-…`); `URL` is that
address when the team gave Help the address of its Help.

A team that writes in more languages has a question of its own in each.
`Translations` are the others, each with its `Language`, `Number` and `Ref`:
for the languages of a page, its `hreflang` links and a sitemap. Only public
ones are there; a list shows one question of each group.

## Members

A customer signs in with a code of six digits that Help mails; it works a
quarter of an hour. The session goes in the header `Help-Member`, never in
the URL; the client does that for the requests made with
`help.WithSession`.

```go
message, err := client.RequestCode(ctx, "lara@example.com") // the same for any address
session, err := client.SignIn(ctx, "lara@example.com", "123456")
if help.IsCode(err, help.CodeCode) { … } // wrong or expired: ask for a new one

mine := help.WithSession(ctx, session.Session) // keep it like a password, such as in a cookie
if session.New {
	_, err = client.SetName(mine, "Lara Mol")
}

asked, err := client.Ask(mine, help.NewQuestion{
	Title: "How do I export my customers?", Body: "I want a CSV.", Category: "agenda", Tags: []string{"afspraken"},
})
var refused *help.Error
if help.IsInvalid(err) {
	errors.As(err, &refused)
	// refused.Fields says per field what is wrong, in the language asked.
}

own, err := client.Questions(mine, help.ListQuery{Mine: true})
```

A question a member asks is **private**: only the member and the team see
it, until the team makes it public. For anyone else it is
`CodeNotFound`, whichever key asks.

```go
answered, err := client.Answer(mine, 12, "Thank you, it works.")
on, err := client.Accept(mine, 12, q.Replies[0].ID)      // the asker only; again takes it away
on, err = client.ToggleSame(mine, 14)                     // «I have the same question»
on, err = client.ToggleFollow(mine, 14)
on, err = client.ToggleHelpful(mine, 14, q.Replies[0].ID) // someone else's answer
err = client.Report(mine, 14, "", "Advertising.")         // the question, or an answer by its ID

img, err := client.UploadImage(mine, "screen.png", "image/png", data)
// Put img.Markdown in the text of the question or answer.

err = client.SignOut(mine)
```

A member's request without a session is not sent: it is
`help.ErrNoSession`. A session that ended is `CodeSignedOut`;
`help.IsSignedOut(err)` says the member should sign in again.

## Visitors

Help limits a team's secret key to 300 requests a minute, 30 of them
changes, for the whole site. Say for whom each request is, and one visitor
cannot use that up for everyone: they then have 100 a minute of their own,
10 of them changes.

```go
ctx := help.WithVisitor(r.Context(), r.RemoteAddr)
```

Give the address of the connection, or the one your own proxy saw; never a
header a visitor can write themselves, such as `X-Forwarded-For` as it came
in.

## Images

An image in a question comes at a signed address of the API, in `HTML`
and in `Images`: it needs no key, so an `<img>` shows it. The address
works a day, an hour or two for a private question's; ask the question
again for a new one.

## Languages

Messages come in Dutch, English or Italian: `nl`, `en` or `it`. Ask per
request with `help.WithLanguage(ctx, "en")`, or for every request with
the option `help.WithDefaultLanguage("en")`; otherwise Help answers in
Dutch. A question is asked in the language of its request. Times are
`time.Time`.

## Errors

Every refusal of the API is a `*help.Error`. It has the HTTP `Status`, a
`Code` to act on, and a `Message` for the person, in the language asked;
`Fields` with `CodeInvalid` and `CodeCode`, and `RetryAfter` with
`CodeTooMany`. The codes are constants (`help.CodeInvalid`,
`help.CodeNotFound`, `help.CodeSignedOut`, `help.CodeForbidden`,
`help.CodeMembersLimit`, …). `help.IsCode(err, code)` checks one, and
`IsNotFound`, `IsInvalid`, `IsTooMany` and `IsSignedOut` the common ones.

## Testing a site

Package `helptest` is a Help in memory: Savage Software's own, with five
categories, seven tags, seven members and ten questions. The code is not
mailed; `LastCode` reads it.

```go
srv := helptest.New()
defer srv.Close()

client := srv.Client() // or help.New(helptest.SecretKey, help.WithBaseURL(srv.BaseURL()))
_, _ = client.RequestCode(ctx, "lara@example.test")
session, _ := client.SignIn(ctx, "lara@example.test", srv.LastCode("lara@example.test"))
asked, _ := client.Ask(help.WithSession(ctx, session.Session), help.NewQuestion{…})

srv.TeamAnswer(asked.Number, "Choose «Export» under Customers.") // the team answers in Help
srv.Publish(asked.Number)                                       // and makes it public
srv.Translate(2, asked.Number)                                  // the same question in two languages
srv.Change(func(s *helptest.Server) { s.Ended = true })         // the team's access ended
```

## The contract

`openapi.json` is the contract of the API (OpenAPI 3.1). It is the same
file as Help's own, and this client's tests check that:

- every type follows it, field for field, and every error code has a
  constant;
- every operation has a method;
- every request the client sends, and every answer of `helptest`, holds
  to it.

Changes that would break a site come in `/api/v2`. Until the client
reaches v1.0.0, its own API may still change in a minor version.

## Conformance

`cmd/conformance` runs one scenario that the Go, JavaScript and PHP
clients all run against the same Help, and prints one JSON object:

```sh
HELP_API=http://localhost:9960/api/v1 HELP_KEY=help_sk_… \
HELP_SESSION=… HELP_TITLE="Conformance go: does the client follow the contract?" \
go run ./cmd/conformance
```

## Development

```sh
task check  # format, lint, tests with -race
```

## Licence

MIT, see [LICENSE](LICENSE).
