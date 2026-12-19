// Package help is the Go client of the API of Help, the questions and
// answers tool of the Savage Software Toolbox: a team's own site shows its
// Help with it (the questions, searching and filtering), and its customers
// sign in with a code by mail to ask, answer and mark.
//
// A site's or app's server talks to Help with the team's secret key:
//
//	client, err := help.New(os.Getenv("HELP_SECRET_KEY"))
//	list, err := client.Questions(help.WithLanguage(ctx, "it"), help.ListQuery{Sort: help.SortSolved})
//	q, err := client.Question(ctx, list.Questions[0].Number, nil)
//
// A customer signs in with the code of the mail; their session goes with
// the requests made with WithSession:
//
//	_, err = client.RequestCode(ctx, "lara@example.com")
//	session, err := client.SignIn(ctx, "lara@example.com", "123456")
//	mine := help.WithSession(ctx, session.Session)
//	asked, err := client.Ask(mine, help.NewQuestion{Title: "How do I export my customers?", Body: "…"})
//	if help.IsInvalid(err) { … } // Error.Fields says per field what is wrong
//
// Errors of the API are *Error, with a Code to act on (CodeInvalid with
// Fields, CodeNotFound, CodeSignedOut, …).
//
// Package helptest is a Help in memory, to test a site without a network.
// The contract the client follows is openapi.json in this repository, the
// same as Help's own.
package help
