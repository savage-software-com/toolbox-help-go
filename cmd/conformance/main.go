// Command conformance runs the scenario that the Go, JS and PHP clients
// of the Help API all run against the same Help, for the end-to-end test
// in toolbox-dev. It reads:
//
//	HELP_API      the API's base URL, such as http://localhost:9960/api/v1
//	HELP_KEY      a secret key of the team (help_sk_…)
//	HELP_SESSION  the session of a member, made by the end-to-end test
//	HELP_TITLE    the title of the question this run asks, its own per client
//
// It reads the Help in Italian, takes the first solved question, asks a
// question as the member, finds it among the member's own, does not find
// it without the session, asks a question too short in Italian (invalid),
// and reads the Help with a wrong key (bad_key). It prints one JSON object
// on stdout; on anything unexpected it prints the error on stderr and
// exits with 1.
package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	help "github.com/savage-software-com/toolbox-help-go"
)

// result is what the scenario printed, the same for every client.
type result struct {
	Client   string `json:"client"`
	Site     string `json:"site"`
	Solved   string `json:"solved"`
	Accepted bool   `json:"accepted"`
	Private  bool   `json:"private"`
	Mine     bool   `json:"mine"`
	Hidden   string `json:"hidden"`
	Invalid  string `json:"invalid"`
	BadKey   string `json:"bad_key"`
}

func main() {
	if err := run(context.Background(), os.Getenv, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "conformance:", err)
		os.Exit(1)
	}
}

// run runs the scenario with the environment of getenv, and writes the
// result to out.
func run(ctx context.Context, getenv func(string) string, out io.Writer) error {
	api, session, title := getenv("HELP_API"), getenv("HELP_SESSION"), getenv("HELP_TITLE")
	if api == "" || session == "" || title == "" {
		return errors.New("HELP_API, HELP_KEY, HELP_SESSION and HELP_TITLE are needed")
	}

	client, err := help.New(getenv("HELP_KEY"), help.WithBaseURL(api))
	if err != nil {
		return err
	}

	r, err := scenario(ctx, client, session, title)
	if err != nil {
		return err
	}

	// g. A wrong key: bad_key.
	wrong, err := help.New("help_sk_wrong", help.WithBaseURL(api))
	if err != nil {
		return err
	}

	_, err = wrong.Site(ctx)

	bad, err := refusal(err, "")
	if err != nil {
		return fmt.Errorf("site with a wrong key: %w", err)
	}

	r.BadKey = bad.Code

	return json.NewEncoder(out).Encode(r)
}

// scenario is the scenario, steps a to f.
func scenario(ctx context.Context, client *help.Client, session, title string) (*result, error) {
	italian := help.WithLanguage(ctx, "it")
	member := help.WithSession(ctx, session)
	r := &result{Client: "go"}

	// a. The Help, in Italian.
	site, err := client.Site(italian)
	if err != nil {
		return nil, fmt.Errorf("site: %w", err)
	}

	r.Site = site.Name

	// b. The first solved question, with its answers, not counted as a view.
	if r.Solved, r.Accepted, err = firstSolved(italian, client); err != nil {
		return nil, err
	}

	// c. The member asks: the question is private.
	asked, err := client.Ask(member, help.NewQuestion{Title: title, Body: "Conformance go"})
	if err != nil {
		return nil, fmt.Errorf("ask: %w", err)
	}

	r.Private = !asked.Public

	// d. It is among the member's own.
	mine, err := client.Questions(member, help.ListQuery{Mine: true})
	if err != nil {
		return nil, fmt.Errorf("mine: %w", err)
	}

	for _, q := range mine.Questions {
		r.Mine = r.Mine || q.Number == asked.Number
	}

	// e. Without the session it is not there.
	_, err = client.Question(ctx, asked.Number, nil)

	hidden, err := refusal(err, help.CodeNotFound)
	if err != nil {
		return nil, fmt.Errorf("the asked question without the session: %w", err)
	}

	r.Hidden = hidden.Code

	// f. A question too short, in Italian: invalid.
	_, err = client.Ask(help.WithLanguage(member, "it"), help.NewQuestion{Title: "Corta", Body: ""})

	invalid, err := refusal(err, help.CodeInvalid)
	if err != nil {
		return nil, fmt.Errorf("ask Corta: %w", err)
	}

	r.Invalid = invalid.Message

	return r, nil
}

// firstSolved is the ref of the first solved question, and whether its
// first answer is the accepted one.
func firstSolved(ctx context.Context, client *help.Client) (string, bool, error) {
	solved, err := client.Questions(ctx, help.ListQuery{Sort: help.SortSolved})
	if err != nil {
		return "", false, fmt.Errorf("solved: %w", err)
	}

	if len(solved.Questions) == 0 {
		return "", false, errors.New("solved: no solved question")
	}

	q, err := client.Question(ctx, solved.Questions[0].Number, &help.QuestionQuery{NoCount: true})
	if err != nil {
		return "", false, fmt.Errorf("question %d: %w", solved.Questions[0].Number, err)
	}

	if len(q.Replies) == 0 {
		return "", false, fmt.Errorf("question %d: solved without answers", q.Number)
	}

	return q.Ref, q.Replies[0].Accepted, nil
}

// refusal is the Error of the API err is, with code ("" for any code);
// an error when err is something else.
func refusal(err error, code string) (*help.Error, error) {
	var e *help.Error

	switch {
	case err == nil:
		return nil, fmt.Errorf("want %s, it went", cmp.Or(code, "an error"))
	case !errors.As(err, &e) || (code != "" && e.Code != code):
		return nil, fmt.Errorf("want %s, got %w", cmp.Or(code, "an error of the API"), err)
	}

	return e, nil
}
