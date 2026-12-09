package httpapi

import (
	"strings"

	"github.com/danielgtaylor/huma/v2/validation"
)

// Huma's validation messages, in the API's words: each is the end of a sentence that starts with the field it's
// about ("must be at least 1"), finished by sentence: "The quantity must be at least 1." A message never repeats what
// the caller sent: where Huma passes a parser's error (which can quote the input), %.0v prints none of it.
//
// They're set before any operation is registered (this package's init), since Huma writes some of them into each
// operation's schema as it's registered.
func init() {
	validation.MsgUnexpectedProperty = "isn't a field this request takes"
	validation.MsgExpectedRFC3339DateTime = "must be a date and time, such as 2026-12-08T09:30:00Z"
	validation.MsgExpectedRFC1123DateTime = "must be a date and time, such as Tue, 08 Dec 2026 09:30:00 GMT"
	validation.MsgExpectedRFC3339Date = "must be a date, such as 2026-12-08"
	validation.MsgExpectedRFC3339Time = "must be a time, such as 09:30:00Z"
	validation.MsgExpectedRFC5322Email = "must be an email address%.0v"
	validation.MsgExpectedRFC5322EmailBare = "must be an email address alone, without a name"
	validation.MsgExpectedRFC5890Hostname = "must be a hostname"
	validation.MsgExpectedRFC2673IPv4 = "must be an IPv4 address"
	validation.MsgExpectedRFC2373IPv6 = "must be an IPv6 address"
	validation.MsgExpectedRFCIPAddr = "must be an IP address"
	validation.MsgExpectedRFC3986URI = "must be a URI%.0v"
	validation.MsgExpectedRFC3986AbsoluteURI = "must be an absolute URI, with a scheme"
	validation.MsgExpectedRFC4122UUID = "must be a UUID%.0v"
	validation.MsgExpectedRFC6570URITemplate = "must be a URI template"
	validation.MsgExpectedRFC6901JSONPointer = "must be a JSON pointer"
	validation.MsgExpectedRFC6901RelativeJSONPointer = "must be a relative JSON pointer"
	validation.MsgExpectedRegexp = "must be a regular expression%.0v"
	validation.MsgExpectedMatchAtLeastOneSchema = "doesn't match any of the forms it can take"
	validation.MsgExpectedMatchExactlyOneSchema = "must match exactly one of the forms it can take"
	validation.MsgExpectedNotMatchSchema = "is in a form that isn't allowed"
	validation.MsgExpectedPropertyNameInObject = "has a key that isn't allowed"
	validation.MsgExpectedBoolean = "must be true or false"
	validation.MsgExpectedNull = "must be null"
	validation.MsgExpectedDuration = "must be a duration, such as 1h30m%.0v"
	validation.MsgExpectedNumber = "must be a number"
	validation.MsgExpectedInteger = "must be a whole number"
	validation.MsgExpectedString = "must be text"
	validation.MsgExpectedBase64String = "must be base64-encoded"
	validation.MsgExpectedArray = "must be a list"
	validation.MsgExpectedObject = "must be an object"
	validation.MsgExpectedArrayItemsUnique = "can't list the same item twice"
	validation.MsgExpectedOneOf = `must be one of "%s"`
	validation.MsgExpectedConst = "must be %v"
	validation.MsgExpectedMinimumNumber = "must be at least %v"
	validation.MsgExpectedExclusiveMinimumNumber = "must be greater than %v"
	validation.MsgExpectedMaximumNumber = "must be at most %v"
	validation.MsgExpectedExclusiveMaximumNumber = "must be less than %v"
	validation.MsgExpectedNumberBeMultipleOf = "must be a multiple of %v"
	validation.MsgExpectedMinLength = "must be at least %d characters"
	validation.MsgExpectedMaxLength = "must be at most %d characters"
	validation.MsgExpectedBePattern = "must be %s"
	validation.MsgExpectedMatchPattern = "must match the pattern %s"
	validation.MsgExpectedMinItems = "must have at least %d items"
	validation.MsgExpectedMaxItems = "must have at most %d items"
	validation.MsgExpectedMinProperties = "must have at least %d keys"
	validation.MsgExpectedMaxProperties = "must have at most %d keys"
	validation.MsgExpectedDependentRequiredProperty = "needs %s when it has %s"
	// MsgExpectedRequiredProperty keeps Huma's words: NewError reads the missing field's name from them, since the
	// error is about the object it's missing from, and turns it into "The name is required." on the field itself.
}

// requiredPrefix and requiredSuffix are Huma's message for a missing field, around the field's name.
const (
	requiredPrefix = "expected required property "
	requiredSuffix = " to be present"
)

// sentence finishes a validation message about field (a dot path): "The quantity must be at least 1." The field is
// named by its last part, in words; an item in a list is "This item"; the body as a whole, "The request body".
func sentence(field, msg string) string {
	msg, _, _ = strings.Cut(msg, "%!") // a Huma message whose arguments outnumber its verbs: never shown
	for _, unit := range []string{"character", "item", "key"} {
		msg = strings.ReplaceAll(msg, " 1 "+unit+"s", " 1 "+unit)
	}
	return subject(field) + " " + msg + "."
}

func subject(field string) string {
	if field == "" {
		return "The request body"
	}
	last := field[strings.LastIndex(field, ".")+1:]
	if strings.Trim(last, "0123456789") == "" {
		return "This item"
	}
	return "The " + strings.NewReplacer("_", " ", "-", " ").Replace(last)
}
