package help_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	help "github.com/savage-software-com/toolbox-help-go"
)

// The contract, openapi.json, is Help's own: the types and methods of the
// client must follow it, and every request the client sends and every
// answer it gets, from helptest or from a real Help, is checked against
// it.

type openAPI struct {
	Paths      map[string]map[string]operation `json:"paths"`
	Components struct {
		Schemas   map[string]*schema   `json:"schemas"`
		Responses map[string]*response `json:"responses"`
	} `json:"components"`
}

type operation struct {
	ID          string               `json:"operationId"`
	Parameters  []parameter          `json:"parameters"`
	RequestBody *response            `json:"requestBody"`
	Responses   map[string]*response `json:"responses"`
}

type parameter struct {
	Name     string  `json:"name"`
	In       string  `json:"in"`
	Required bool    `json:"required"`
	Schema   *schema `json:"schema"`
}

type response struct {
	Ref     string                              `json:"$ref"`
	Content map[string]struct{ Schema *schema } `json:"content"`
}

type schema struct {
	Ref                  string             `json:"$ref"`
	Type                 any                `json:"type"`
	Format               string             `json:"format"`
	Enum                 []any              `json:"enum"`
	Minimum              *float64           `json:"minimum"`
	Maximum              *float64           `json:"maximum"`
	MinLength            *int               `json:"minLength"`
	MaxLength            *int               `json:"maxLength"`
	MaxItems             *int               `json:"maxItems"`
	Pattern              string             `json:"pattern"`
	Description          string             `json:"description"`
	OneOf                []*schema          `json:"oneOf"`
	Properties           map[string]*schema `json:"properties"`
	Required             []string           `json:"required"`
	AdditionalProperties json.RawMessage    `json:"additionalProperties"`
	Items                *schema            `json:"items"`
}

var (
	contractOnce sync.Once
	contract     openAPI
)

func loadContract(t *testing.T) *openAPI {
	t.Helper()

	contractOnce.Do(func() {
		data, err := os.ReadFile("openapi.json")
		if err == nil {
			err = json.Unmarshal(data, &contract)
		}

		if err != nil {
			panic("openapi.json: " + err.Error())
		}
	})

	return &contract
}

// The copy of the contract is Help's own, when a checkout of Help is
// beside this one.
func TestTheContractIsHelps(t *testing.T) {
	theirs, err := os.ReadFile("../help/api/openapi.json")
	if err != nil {
		t.Skip("no checkout of Help beside this one: the copy of openapi.json is not compared")
	}

	ours, err := os.ReadFile("openapi.json")
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(ours, theirs) {
		t.Fatal("openapi.json differs from Help's api/openapi.json: copy it, and follow the change")
	}
}

// The Go types have the fields of the contract's schemas, no more, no less.
func TestTheTypesFollowTheContract(t *testing.T) {
	c := loadContract(t)

	types := map[string]any{
		"Problem":         help.Error{},
		"Label":           help.Label{},
		"Tag":             help.Tag{},
		"Site":            help.Site{},
		"QuestionSummary": help.QuestionSummary{},
		"Translation":     help.Translation{},
		"QuestionList":    help.QuestionList{},
		"ImageRef":        help.ImageRef{},
		"Answer":          help.Answer{},
		"Marks":           help.Marks{},
		"Can":             help.Can{},
		"Question":        help.Question{},
		"NewQuestion":     help.NewQuestion{},
		"NewAnswerResult": help.AnswerResult{},
		"Session":         help.Session{},
		"Member":          help.Member{},
		"Image":           help.Image{},
	}

	// Bodies of one or two fields, which the client builds or reads in
	// place.
	inline := []string{"NewAnswer", "Toggled", "Accept", "Report", "CodeRequest", "Accepted", "SessionRequest", "MemberUpdate"}

	for name, s := range c.Components.Schemas {
		v, ok := types[name]
		if !ok {
			if !slices.Contains(inline, name) {
				t.Errorf("the schema %s has no Go type", name)
			}

			continue
		}

		fields := map[string]bool{}

		for _, f := range reflect.VisibleFields(reflect.TypeOf(v)) {
			tag, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if tag == "" || tag == "-" {
				continue
			}

			fields[tag] = true

			if _, ok := s.Properties[tag]; !ok {
				t.Errorf("%s.%s (%s) is not in the contract", name, f.Name, tag)
			}
		}

		for property := range s.Properties {
			if !fields[property] {
				t.Errorf("the contract's %s.%s has no field in help.%s", name, property, reflect.TypeOf(v).Name())
			}
		}
	}
}

// Every code of the contract's Problem has a constant, and every constant
// is in the contract. The contract names them in the description of
// Problem.error: "What went wrong: a, b, … or z."
func TestEveryErrorCodeHasAConstant(t *testing.T) {
	c := loadContract(t)

	codes := []string{
		help.CodeBadKey, help.CodeSecretInBrowser, help.CodeOrigin, help.CodeEnded, help.CodeSignIn, help.CodeSignedOut,
		help.CodeBadJSON, help.CodeInvalid, help.CodeCode, help.CodeMembersLimit, help.CodeNotFound, help.CodeForbidden,
		help.CodeTooLarge, help.CodeBadImage, help.CodeTooMany, help.CodeServerError,
	}

	description := c.Components.Schemas["Problem"].Properties["error"].Description
	_, list, _ := strings.Cut(strings.TrimSuffix(description, "."), ": ")
	enum := strings.Split(strings.Replace(list, " or ", ", ", 1), ", ")

	slices.Sort(codes)
	slices.Sort(enum)

	if !slices.Equal(codes, enum) {
		t.Fatalf("the codes %v, the contract %v", codes, enum)
	}
}

// The orders of the client are the contract's.
func TestTheOrdersAreTheContracts(t *testing.T) {
	c := loadContract(t)

	enum := func(path, name string) []string {
		var out []string

		for _, p := range c.Paths[path]["get"].Parameters {
			if p.Name == name {
				for _, v := range p.Schema.Enum {
					out = append(out, fmt.Sprint(v))
				}
			}
		}

		return out
	}

	if sorts := enum("/questions", "sort"); !slices.Equal(sorts, []string{
		help.SortNew, help.SortPopular, help.SortUnanswered, help.SortSolved,
	}) {
		t.Errorf("the sorts of the contract %v", sorts)
	}

	if answers := enum("/questions/{number}", "answers"); !slices.Equal(answers, []string{help.AnswersBest, help.AnswersNewest}) {
		t.Errorf("the orders of the answers of the contract %v", answers)
	}
}

// methods are the Client's method for each operation of the contract.
var methods = map[string]string{
	"getSite": "Site", "listQuestions": "Questions", "askQuestion": "Ask", "getQuestion": "Question",
	"answerQuestion": "Answer", "toggleSameQuestion": "ToggleSame", "toggleFollow": "ToggleFollow",
	"acceptAnswer": "Accept", "report": "Report", "toggleHelpful": "ToggleHelpful", "requestCode": "RequestCode",
	"createSession": "SignIn", "endSession": "SignOut", "getMe": "Me", "updateMe": "SetName", "uploadImage": "UploadImage",
	// An image is at the signed address a question or UploadImage gives,
	// for an <img>: the client does not ask for it.
	"getImage": "",
}

// Every operation of the contract has a method of the Client.
func TestEveryOperationHasAMethod(t *testing.T) {
	c := loadContract(t)
	client := reflect.TypeOf(&help.Client{})

	for path, ops := range c.Paths {
		for method, op := range ops {
			name, ok := methods[op.ID]
			if !ok {
				t.Errorf("%s %s (%s) has no method of the client", strings.ToUpper(method), path, op.ID)

				continue
			}

			if _, ok := client.MethodByName(name); name != "" && !ok {
				t.Errorf("%s: the client has no method %s", op.ID, name)
			}
		}
	}
}

// checking is an http.RoundTripper that checks every request and every
// answer of the API against the contract.
type checking struct {
	t    *testing.T
	next http.RoundTripper
	base string
	// answersOnly checks only the answers, for a test that sends what the
	// contract refuses on purpose.
	answersOnly bool
}

func checked(t *testing.T, base string) *http.Client {
	t.Helper()

	return &http.Client{Transport: checking{t: t, next: http.DefaultTransport, base: base}, Timeout: 30 * time.Second}
}

// checkedAnswers is checked for the answers only.
func checkedAnswers(t *testing.T, base string) *http.Client {
	t.Helper()

	return &http.Client{
		Transport: checking{t: t, next: http.DefaultTransport, base: base, answersOnly: true}, Timeout: 30 * time.Second,
	}
}

func (c checking) RoundTrip(r *http.Request) (*http.Response, error) {
	path := r.URL.Path
	if u, err := url.Parse(c.base); err == nil {
		path = strings.TrimPrefix(path, u.Path)
	}

	var sent []byte

	if r.Body != nil {
		var err error

		sent, err = io.ReadAll(r.Body)
		_ = r.Body.Close()

		if err != nil {
			return nil, err
		}

		r.Body = io.NopCloser(bytes.NewReader(sent))
	}

	if !c.answersOnly {
		checkRequest(c.t, r, path, sent)
	}

	resp, err := c.next.RoundTrip(r)
	if err != nil {
		return resp, err
	}

	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()

	if err != nil {
		return nil, err
	}

	resp.Body = io.NopCloser(bytes.NewReader(body))

	checkContract(c.t, r.Method, path, resp.StatusCode, resp.Header, string(body))

	return resp, nil
}

func (c *openAPI) template(path string) (string, bool) {
	parts := strings.Split(path, "/")

	for tmpl := range c.Paths {
		want := strings.Split(tmpl, "/")
		if len(want) != len(parts) {
			continue
		}

		match := true

		for i := range want {
			if !strings.HasPrefix(want[i], "{") && want[i] != parts[i] {
				match = false

				break
			}
		}

		if match {
			return tmpl, true
		}
	}

	return "", false
}

// operation is the operation of method and path, or false after an error.
func (c *openAPI) operation(t *testing.T, method, path string) (string, *operation, bool) {
	t.Helper()

	tmpl, ok := c.template(path)
	if !ok {
		t.Errorf("contract: %s %s is not in openapi.json", method, path)

		return "", nil, false
	}

	op, ok := c.Paths[tmpl][strings.ToLower(method)]
	if !ok {
		t.Errorf("contract: %s %s is not in openapi.json", method, tmpl)

		return "", nil, false
	}

	return tmpl, &op, true
}

// checkRequest checks the parameters and the body of a request.
func checkRequest(t *testing.T, r *http.Request, path string, body []byte) {
	t.Helper()

	c := loadContract(t)

	tmpl, op, ok := c.operation(t, r.Method, path)
	if !ok {
		return
	}

	where := fmt.Sprintf("contract: the request %s %s", r.Method, tmpl)
	query := r.URL.Query()

	for name := range query {
		if !slices.ContainsFunc(op.Parameters, func(p parameter) bool { return p.In == "query" && p.Name == name }) {
			t.Errorf("%s: the query parameter %q is not in the contract", where, name)
		}
	}

	segments, names := strings.Split(path, "/"), strings.Split(tmpl, "/")

	for _, p := range op.Parameters {
		var value string

		switch p.In {
		case "path":
			value = segments[slices.Index(names, "{"+p.Name+"}")]
		case "query":
			if _, ok := query[p.Name]; !ok {
				if p.Required {
					t.Errorf("%s: the query parameter %q is required", where, p.Name)
				}

				continue
			}

			value = query.Get(p.Name)
		case "header":
			value = r.Header.Get(p.Name)
			if value == "" {
				if p.Required {
					t.Errorf("%s: the header %q is required", where, p.Name)
				}

				continue
			}
		}

		for _, problem := range c.validate(p.Schema, parameterValue(p.Schema, value), p.Name) {
			t.Errorf("%s: %s", where, problem)
		}
	}

	checkRequestBody(t, c, op, where, r.Header.Get("Content-Type"), body)
}

// parameterValue is value as the JSON value the schema expects.
func parameterValue(s *schema, value string) any {
	if s != nil && (s.Type == "integer" || s.Type == "number") {
		return json.Number(value)
	}

	return value
}

func checkRequestBody(t *testing.T, c *openAPI, op *operation, where, contentType string, body []byte) {
	t.Helper()

	if op.RequestBody == nil {
		if len(body) > 0 {
			t.Errorf("%s: the contract has no body, the client sent %q", where, body)
		}

		return
	}

	kind, _, _ := strings.Cut(contentType, ";")

	content, ok := op.RequestBody.Content[kind]
	if !ok {
		t.Errorf("%s: media type %q not in the contract", where, kind)

		return
	}

	if kind != "application/json" {
		if len(body) == 0 {
			t.Errorf("%s: an empty body", where)
		}

		return
	}

	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()

	var v any
	if err := decoder.Decode(&v); err != nil {
		t.Errorf("%s: not JSON: %v", where, err)

		return
	}

	for _, problem := range c.validate(content.Schema, v, "$") {
		t.Errorf("%s: %s", where, problem)
	}
}

func checkContract(t *testing.T, method, path string, status int, header http.Header, body string) {
	t.Helper()

	c := loadContract(t)

	tmpl, op, ok := c.operation(t, method, path)
	if !ok {
		return
	}

	where := fmt.Sprintf("contract: %s %s → %d", method, tmpl, status)

	answer, ok := op.Responses[strconv.Itoa(status)]
	if !ok {
		t.Errorf("%s: status not in the contract (%s)", where, body)

		return
	}

	if answer.Ref != "" {
		answer = c.Components.Responses[strings.TrimPrefix(answer.Ref, "#/components/responses/")]
	}

	if len(answer.Content) == 0 {
		if body != "" {
			t.Errorf("%s: the contract has no body, the API sent %q", where, body)
		}

		return
	}

	kind, _, _ := strings.Cut(header.Get("Content-Type"), ";")

	content, ok := answer.Content[kind]
	if !ok {
		t.Errorf("%s: media type %q not in the contract", where, kind)

		return
	}

	if kind != "application/json" {
		return
	}

	decoder := json.NewDecoder(strings.NewReader(body))
	decoder.UseNumber()

	var v any
	if err := decoder.Decode(&v); err != nil {
		t.Errorf("%s: not JSON: %v", where, err)

		return
	}

	for _, problem := range c.validate(content.Schema, v, "$") {
		t.Errorf("%s: %s", where, problem)
	}
}

func (c *openAPI) validate(s *schema, v any, where string) []string {
	for s != nil && s.Ref != "" {
		s = c.Components.Schemas[strings.TrimPrefix(s.Ref, "#/components/schemas/")]
	}

	if s == nil {
		return []string{where + ": no schema"}
	}

	if problem := validType(s, v, where); problem != "" {
		return []string{problem}
	}

	if len(s.OneOf) > 0 {
		return c.validOneOf(s, v, where)
	}

	if len(s.Enum) > 0 && !slices.ContainsFunc(s.Enum, func(e any) bool { return fmt.Sprint(e) == fmt.Sprint(v) }) {
		return []string{fmt.Sprintf("%s: %v is not one of %v", where, v, s.Enum)}
	}

	switch value := v.(type) {
	case string:
		return append(validFormat(s.Format, value, where), validLength(s, value, where)...)
	case json.Number:
		return validRange(s, value, where)
	case []any:
		var problems []string

		if s.MaxItems != nil && len(value) > *s.MaxItems {
			problems = append(problems, fmt.Sprintf("%s: %d items, the contract allows %d", where, len(value), *s.MaxItems))
		}

		for i, item := range value {
			problems = append(problems, c.validate(s.Items, item, fmt.Sprintf("%s[%d]", where, i))...)
		}

		return problems
	case map[string]any:
		return c.validObject(s, value, where)
	}

	return nil
}

// validOneOf checks that v holds to exactly one of the schemas of oneOf.
func (c *openAPI) validOneOf(s *schema, v any, where string) []string {
	var (
		fits     int
		problems []string
	)

	for _, one := range s.OneOf {
		found := c.validate(one, v, where)
		if len(found) == 0 {
			fits++
		}

		problems = append(problems, found...)
	}

	switch fits {
	case 1:
		return nil
	case 0:
		return problems
	}

	return []string{fmt.Sprintf("%s: %v holds to more than one schema of oneOf", where, v)}
}

func validType(s *schema, v any, where string) string {
	var types []string

	switch t := s.Type.(type) {
	case string:
		types = []string{t}
	case []any:
		for _, one := range t {
			types = append(types, fmt.Sprint(one))
		}
	}

	if len(types) == 0 {
		return ""
	}

	got := "null"

	switch value := v.(type) {
	case string:
		got = "string"
	case bool:
		got = "boolean"
	case json.Number:
		got = "number"
		if _, err := value.Int64(); err == nil {
			got = "integer"
		}
	case []any:
		got = "array"
	case map[string]any:
		got = "object"
	}

	if slices.Contains(types, got) || (got == "integer" && slices.Contains(types, "number")) {
		return ""
	}

	return fmt.Sprintf("%s: %s, the contract says %v", where, got, types)
}

func validFormat(format, value, where string) []string {
	switch format {
	case "date-time":
		if _, err := time.Parse(time.RFC3339Nano, value); err != nil {
			return []string{fmt.Sprintf("%s: %q is no RFC 3339 time", where, value)}
		}
	case "date":
		if _, err := time.Parse(time.DateOnly, value); err != nil {
			return []string{fmt.Sprintf("%s: %q is no day YYYY-MM-DD", where, value)}
		}
	case "uri":
		if u, err := url.Parse(value); err != nil || u.Scheme == "" || u.Host == "" {
			return []string{fmt.Sprintf("%s: %q is no absolute URL", where, value)}
		}
	case "email":
		if local, domain, ok := strings.Cut(value, "@"); !ok || local == "" || !strings.Contains(domain, ".") {
			return []string{fmt.Sprintf("%s: %q is no e-mail address", where, value)}
		}
	}

	return nil
}

// validLength checks the length and the pattern of a string.
func validLength(s *schema, value, where string) []string {
	n := len([]rune(value))

	switch {
	case s.MinLength != nil && n < *s.MinLength, s.MaxLength != nil && n > *s.MaxLength:
		return []string{fmt.Sprintf("%s: %d characters, out of the contract's length", where, n)}
	case s.Pattern != "" && !regexp.MustCompile(s.Pattern).MatchString(value):
		return []string{fmt.Sprintf("%s: %q does not match %s", where, value, s.Pattern)}
	}

	return nil
}

func validRange(s *schema, value json.Number, where string) []string {
	n, err := value.Float64()
	if err != nil {
		return []string{fmt.Sprintf("%s: %q is no number", where, value)}
	}

	if (s.Minimum != nil && n < *s.Minimum) || (s.Maximum != nil && n > *s.Maximum) {
		return []string{fmt.Sprintf("%s: %v is out of the contract's range", where, value)}
	}

	return nil
}

func (c *openAPI) validObject(s *schema, value map[string]any, where string) []string {
	var problems []string

	for _, name := range s.Required {
		if _, ok := value[name]; !ok {
			problems = append(problems, fmt.Sprintf("%s: %q is required", where, name))
		}
	}

	closed := bytes.Equal(bytes.TrimSpace(s.AdditionalProperties), []byte("false"))

	var extra *schema
	if !closed && len(s.AdditionalProperties) > 0 && s.AdditionalProperties[0] == '{' {
		extra = &schema{}
		_ = json.Unmarshal(s.AdditionalProperties, extra)
	}

	for name, field := range value {
		if property, ok := s.Properties[name]; ok {
			problems = append(problems, c.validate(property, field, where+"."+name)...)

			continue
		}

		switch {
		case closed:
			problems = append(problems, fmt.Sprintf("%s: %q is not in the contract", where, name))
		case extra != nil:
			problems = append(problems, c.validate(extra, field, where+"."+name)...)
		}
	}

	return problems
}

// The checks themselves catch what breaks the contract.
func TestTheChecksCatchWhatBreaksTheContract(t *testing.T) {
	c := loadContract(t)

	decode := func(body string) any {
		decoder := json.NewDecoder(strings.NewReader(body))
		decoder.UseNumber()

		var v any
		if err := decoder.Decode(&v); err != nil {
			t.Fatal(err)
		}

		return v
	}

	site := &schema{Ref: "#/components/schemas/Site"}
	cases := map[string]string{
		"a field too many":      `{"name":"a","intro":"","categories":[],"tags":[],"x":1}`,
		"no tags":               `{"name":"a","intro":"","categories":[]}`,
		"a label without name":  `{"name":"a","intro":"","categories":[{"slug":"a"}],"tags":[]}`,
		"a count no number":     `{"name":"a","intro":"","categories":[{"slug":"a","name":"A","questions":"1"}],"tags":[]}`,
		"an address no URL":     `{"name":"a","intro":"","url":"/help","categories":[],"tags":[]}`,
		"a contact no address":  `{"name":"a","intro":"","contact_email":"support","categories":[],"tags":[]}`,
		"categories not a list": `{"name":"a","intro":"","categories":{},"tags":[]}`,
	}

	for name, body := range cases {
		if len(c.validate(site, decode(body), "$")) == 0 {
			t.Errorf("%s: no problem found", name)
		}
	}

	good := `{"name":"a","intro":"","contact_email":"support@example.test","url":"https://example.test/help",` +
		`"categories":[{"slug":"a","name":"A","questions":2}],"tags":[{"slug":"b","name":"B"}]}`
	if problems := c.validate(site, decode(good), "$"); len(problems) > 0 {
		t.Errorf("a good site: %v", problems)
	}

	question := &schema{Ref: "#/components/schemas/NewQuestion"}
	for name, body := range map[string]string{
		"a title too short": `{"title":"Corta","body":"b"}`,
		"six tags":          `{"title":"Long enough a title","body":"b","tags":["a","b","c","d","e","f"]}`,
		"no body":           `{"title":"Long enough a title"}`,
	} {
		if len(c.validate(question, decode(body), "$")) == 0 {
			t.Errorf("%s: no problem found", name)
		}
	}

	if len(
		c.validate(&schema{Ref: "#/components/schemas/SessionRequest"}, decode(`{"email":"a@b.test","code":"12345"}`), "$"),
	) == 0 {
		t.Error("a code of five digits: no problem found")
	}

	if len(c.validate(&schema{Type: "integer", Minimum: ptr(1.0)}, json.Number("0"), "number")) == 0 {
		t.Error("question 0: no problem found")
	}
}

func ptr[T any](v T) *T { return &v }
