package help

import "time"

// The types follow the contract of the API, openapi.json, field for field.
// Times are RFC 3339. Texts are Markdown (Body) and the safe HTML Help
// wrote from it (HTML).

// The orders of the list of questions (ListQuery.Sort).
const (
	SortNew        = "new"
	SortPopular    = "popular"
	SortUnanswered = "unanswered"
	SortSolved     = "solved"
)

// The orders of a question's answers (QuestionQuery.Answers); the accepted
// one stays first.
const (
	AnswersBest   = "best"
	AnswersNewest = "newest"
)

// Label is a category or a tag of the Help, with how many questions have
// it.
type Label struct {
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	Questions int    `json:"questions"`
}

// Tag is a tag of a question.
type Tag struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// Site is the team's Help: its name, introduction, contact address,
// address on the team's own site, categories and tags.
type Site struct {
	Name         string `json:"name"`
	Intro        string `json:"intro"`
	ContactEmail string `json:"contact_email,omitempty"`
	// URL is the Help on the team's own site, when the team gave it.
	URL        string  `json:"url,omitempty"`
	Categories []Label `json:"categories"`
	Tags       []Label `json:"tags"`
}

// QuestionSummary is a question in a list.
type QuestionSummary struct {
	Number int `json:"number"`
	// Ref is the number and the title, for an address: 12-how-do-i-….
	Ref     string `json:"ref"`
	Title   string `json:"title"`
	Excerpt string `json:"excerpt"`
	// Language is the language it was asked in: one of the team's, such as da.
	Language string `json:"language"`
	// Category is nil for a question without one.
	Category *Label `json:"category,omitempty"`
	Tags     []Tag  `json:"tags"`
	// Author is the name the asker goes by.
	Author string `json:"author"`
	ByTeam bool   `json:"by_team"`
	// Public is false for a question only its asker and the team see.
	Public       bool `json:"public"`
	Pinned       bool `json:"pinned"`
	Solved       bool `json:"solved"`
	Answers      int  `json:"answers"`
	SameQuestion int  `json:"same_question"`
	Views        int  `json:"views"`
	// Mine is the member's own question.
	Mine bool `json:"mine"`
	// Indexable is public with an answer: for search engines. Anything
	// else is noindex.
	Indexable  bool      `json:"indexable"`
	CreatedAt  time.Time `json:"created_at"`
	ActivityAt time.Time `json:"activity_at"`
	// URL is the question on the team's own site, when the team gave its
	// address.
	URL string `json:"url,omitempty"`
	// Translations are the same question in the team's other languages, by
	// language: only public ones, whoever asks. Empty for a question
	// without them, and from a Help before them.
	Translations []Translation `json:"translations"`
}

// Translation is a public question in another language: what a site needs
// to link to it.
type Translation struct {
	Language string `json:"language"`
	Number   int    `json:"number"`
	// Ref is the number and the title, for an address: 12-how-do-i-….
	Ref string `json:"ref"`
	// Indexable is with an answer: for search engines. Anything else is
	// noindex.
	Indexable  bool      `json:"indexable"`
	ActivityAt time.Time `json:"activity_at"`
}

// QuestionList is a page of questions. The first page of SortNew without
// a search or filter has the pinned questions apart.
type QuestionList struct {
	Questions []QuestionSummary `json:"questions"`
	Pinned    []QuestionSummary `json:"pinned"`
	Page      int               `json:"page"`
	More      bool              `json:"more"`
	// Total is how many questions the list has on all its pages, and
	// PageSize how many a page has; 0 from a Help before them.
	Total    int `json:"total,omitempty"`
	PageSize int `json:"page_size,omitempty"`
}

// ListQuery asks for a page of questions; the zero value is the first
// page of the newest.
type ListQuery struct {
	// Sort is SortNew (when empty), SortPopular, SortUnanswered or
	// SortSolved.
	Sort string
	// Query are words the title or text has.
	Query string
	// Category and Tag are slugs.
	Category string
	Tag      string
	// Page is the page, from 1; 20 questions a page.
	Page int
	// Mine asks for only the member's own questions; it needs a session.
	Mine bool
}

// QuestionQuery asks for a question in another way than the defaults.
type QuestionQuery struct {
	// Answers is AnswersBest (when empty) or AnswersNewest.
	Answers string
	// NoCount does not count the request as a view, such as for a page a
	// server renders again.
	NoCount bool
}

// ImageRef is an image of a question's text, at a signed address of the
// API that works a day (an hour or two for a private question's).
type ImageRef struct {
	ID     string `json:"id"`
	URL    string `json:"url"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// Answer is an answer to a question.
type Answer struct {
	ID     string `json:"id"`
	Author string `json:"author"`
	ByTeam bool   `json:"by_team"`
	// Body is Markdown; HTML the safe HTML Help wrote from it.
	Body        string    `json:"body"`
	HTML        string    `json:"html"`
	Accepted    bool      `json:"accepted"`
	Helpful     int       `json:"helpful"`
	Mine        bool      `json:"mine"`
	HelpfulByMe bool      `json:"helpful_by_me"`
	CreatedAt   time.Time `json:"created_at"`
}

// Marks are what the member did with a question.
type Marks struct {
	SameQuestion bool `json:"same_question"`
	Follows      bool `json:"follows"`
}

// Can are what the visitor may do with a question: answer it, accept an
// answer (the asker), and mark it.
type Can struct {
	Answer bool `json:"answer"`
	Accept bool `json:"accept"`
	Mark   bool `json:"mark"`
}

// Question is a question with its text and its answers (Replies), the
// accepted one first.
type Question struct {
	QuestionSummary

	// Body is Markdown, with images as ![name](image:id); HTML the safe
	// HTML, with the images at signed addresses of the API.
	Body    string     `json:"body"`
	HTML    string     `json:"html"`
	Images  []ImageRef `json:"images"`
	Replies []Answer   `json:"replies"`
	Marks   Marks      `json:"marks"`
	Can     Can        `json:"can"`
}

// NewQuestion is a question a member asks. Body is Markdown, with images
// as UploadImage gives them.
type NewQuestion struct {
	// Title is 10 to 200 characters.
	Title string `json:"title"`
	Body  string `json:"body"`
	// Category is a category's slug.
	Category string `json:"category,omitempty"`
	// Tags are tags' slugs, at most five.
	Tags []string `json:"tags,omitempty"`
}

// AnswerResult is an answer just placed.
type AnswerResult struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"created_at"`
}

// Member is a customer of the team signed in to its Help.
type Member struct {
	// Name is the name the member goes by.
	Name  string `json:"name"`
	Email string `json:"email"`
}

// Session is a member signed in with a code. Keep Session like a password
// and give it to WithSession.
type Session struct {
	Session   string    `json:"session"`
	ExpiresAt time.Time `json:"expires_at"`
	// New is a member since this sign-in: let them choose a name (SetName).
	New    bool   `json:"new"`
	Member Member `json:"member"`
}

// Image is an image just sent; put Markdown in the text of the question
// or answer. Until that text is sent, only the member sees it.
type Image struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	URL      string `json:"url"`
	Markdown string `json:"markdown"`
}
