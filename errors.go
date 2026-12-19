package help

import (
	"errors"
	"fmt"
	"time"
)

// The codes of the API's errors (Error.Code).
const (
	// CodeBadKey: no key, or one that is wrong or revoked.
	CodeBadKey = "bad_key"
	// CodeSecretInBrowser: a secret key sent from a browser. Revoke it.
	CodeSecretInBrowser = "secret_in_browser"
	// CodeOrigin: a public key used from a site not on the team's list.
	CodeOrigin = "origin"
	// CodeEnded: the team's access to Help has ended.
	CodeEnded = "ended"
	// CodeSignIn: the request needs a member signed in (WithSession).
	CodeSignIn = "sign_in"
	// CodeSignedOut: the member's session ended; sign in with a new code.
	CodeSignedOut = "signed_out"
	// CodeBadJSON: Help did not understand the request.
	CodeBadJSON = "bad_json"
	// CodeInvalid: Fields says per field what is wrong (title, body,
	// category, tags, email, name, reason, image, sort).
	CodeInvalid = "invalid"
	// CodeCode: the code of the mail is wrong, expired or used.
	CodeCode = "code"
	// CodeMembersLimit: the team's Help has as many members as its package
	// allows; the message says to tell the team.
	CodeMembersLimit = "members_limit"
	// CodeNotFound: no such question or answer, or not one the visitor may
	// see.
	CodeNotFound = "not_found"
	// CodeForbidden: the member may not do this, such as accept an answer
	// to someone else's question.
	CodeForbidden = "forbidden"
	// CodeTooLarge: the image is too large.
	CodeTooLarge = "too_large"
	// CodeBadImage: the image did not arrive whole.
	CodeBadImage = "bad_image"
	// CodeTooMany: too many requests, or codes; see Error.RetryAfter.
	CodeTooMany = "too_many"
	// CodeServerError: Help could not do it now; the message holds a
	// request ID.
	CodeServerError = "server_error"
)

// Error is a request the API refused or could not do.
type Error struct {
	// Status is the HTTP status.
	Status int `json:"-"`
	// Code is what to act on, one of the Code constants.
	Code string `json:"error"`
	// Message is a sentence for the person, in the language asked.
	Message string `json:"message"`
	// Fields says per field what is wrong, for CodeInvalid and CodeCode.
	Fields map[string]string `json:"fields,omitempty"`
	// RetryAfter is how long to wait, for CodeTooMany.
	RetryAfter time.Duration `json:"-"`
}

func (e *Error) Error() string {
	return fmt.Sprintf("help: %d %s: %s", e.Status, e.Code, e.Message)
}

// IsCode reports whether err is an Error of the API with code.
func IsCode(err error, code string) bool {
	var e *Error

	return errors.As(err, &e) && e.Code == code
}

// IsNotFound reports whether the question or answer does not exist, or is
// not one the visitor may see.
func IsNotFound(err error) bool { return IsCode(err, CodeNotFound) }

// IsInvalid reports whether the request was refused per field; the
// Error's Fields says what is wrong.
func IsInvalid(err error) bool { return IsCode(err, CodeInvalid) }

// IsTooMany reports whether there were too many requests; the Error's
// RetryAfter says how long to wait.
func IsTooMany(err error) bool { return IsCode(err, CodeTooMany) }

// IsSignedOut reports whether the request needs the member to sign in
// (again): no session, or one that ended.
func IsSignedOut(err error) bool { return IsCode(err, CodeSignIn) || IsCode(err, CodeSignedOut) }

// ErrNoSession is a request that needs a member without a session
// (WithSession); it is not sent.
var ErrNoSession = errors.New("help: the request needs a member's session (WithSession)")
