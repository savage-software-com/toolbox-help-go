package help_test

import (
	"context"
	"fmt"

	help "github.com/savage-software-com/toolbox-help-go"
	"github.com/savage-software-com/toolbox-help-go/helptest"
)

// A site shows the solved questions of the team's Help.
func Example() {
	srv := helptest.New() // on a site: help.New(os.Getenv("HELP_SECRET_KEY"))
	defer srv.Close()

	client := srv.Client()

	list, err := client.Questions(context.Background(), help.ListQuery{Sort: help.SortSolved, Category: "flow"})
	if err != nil {
		panic(err)
	}

	for _, q := range list.Questions {
		fmt.Printf("%s (%d answers)\n", q.Title, q.Answers)
	}

	// Output:
	// Hoe koppel ik een deelbetaling aan een inkoop? (2 answers)
	// Kan ik een bon scannen met mijn telefoon? (1 answers)
}

// A customer signs in with the code of the mail and asks a question; it
// is private until the team makes it public.
func ExampleClient_SignIn() {
	srv := helptest.New()
	defer srv.Close()

	client := srv.Client()
	ctx := help.WithLanguage(context.Background(), "en")

	message, err := client.RequestCode(ctx, "lara@example.test")
	if err != nil {
		panic(err)
	}

	fmt.Println(message)

	session, err := client.SignIn(ctx, "lara@example.test", srv.LastCode("lara@example.test")) // the code from the mail
	if err != nil {
		panic(err)
	}

	mine := help.WithSession(ctx, session.Session) // keep session.Session like a password

	if _, err := client.Ask(mine, help.NewQuestion{Title: "Help?", Body: "…"}); help.IsInvalid(err) {
		fmt.Println("title:", err.(*help.Error).Fields["title"]) //nolint:errorlint // IsInvalid said it is one
	}

	asked, err := client.Ask(mine, help.NewQuestion{Title: "How do I export my customers?", Body: "As a CSV."})
	if err != nil {
		panic(err)
	}

	fmt.Println(asked.Ref, asked.Public, asked.Mine)

	// Output:
	// If this address is right, a code is in your mail. It works for a quarter of an hour.
	// title: At least 10 characters: ask your question in a sentence.
	// 11-how-do-i-export-my-customers false true
}
