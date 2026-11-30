package validation

import (
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/go-playground/validator/v10"
)

var TagRE = regexp.MustCompile(`\A[\w][\w\-]+[\w]\z`)

var validate = newValidator()

// newValidator reports fields by their JSON name, so errors say "base_url"
// rather than "BaseURL". Fields without a JSON name keep their Go name.
func newValidator() *validator.Validate {
	v := validator.New()
	v.RegisterTagNameFunc(func(fld reflect.StructField) string {
		name, _, _ := strings.Cut(fld.Tag.Get("json"), ",")
		if name == "-" {
			return ""
		}
		return name
	})
	return v
}

type ErrorResponse struct {
	FailedField string
	Tag         string
	Value       string
	// Field is the path to the field using JSON names, e.g. "test_cases[2].title"
	Field string
	// Message says in plain words what is wrong with the field
	Message string
}

type validationErrors []ErrorResponse

func ValidateStruct(data any) validationErrors {
	var errors []ErrorResponse
	err := validate.Struct(data)
	if err != nil {
		for _, err := range err.(validator.ValidationErrors) {
			field := fieldPath(err)
			errors = append(errors, ErrorResponse{
				FailedField: err.StructNamespace(),
				Tag:         err.Tag(),
				Value:       err.Param(),
				Field:       field,
				Message:     message(field, err),
			})
		}
	}
	return errors
}

func (v validationErrors) Error() string {
	arr := make([]string, 0, len(v))
	for _, entry := range v {
		arr = append(arr, entry.Message)
	}

	return strings.Join(arr, "; ")
}

// fieldPath drops the root struct name from the namespace, so
// "BulkCreateTestCases.test_cases[2].title" becomes "test_cases[2].title".
func fieldPath(err validator.FieldError) string {
	ns := err.Namespace()
	if _, rest, ok := strings.Cut(ns, "."); ok {
		return rest
	}
	return ns
}

func message(field string, err validator.FieldError) string {
	param := err.Param()
	switch err.Tag() {
	case "required":
		return fmt.Sprintf("%s is required", field)
	case "required_without":
		return fmt.Sprintf("%s is required when %s is not given", field, snakeCase(param))
	case "url":
		return fmt.Sprintf("%s must be an absolute URL, e.g. https://staging.example.com", field)
	case "uuid":
		return fmt.Sprintf("%s must be a valid UUID", field)
	case "email":
		return fmt.Sprintf("%s must be a valid email address", field)
	case "e164":
		return fmt.Sprintf("%s must be a phone number in international format, e.g. +265991234567", field)
	case "iso3166_1_alpha2":
		return fmt.Sprintf("%s must be a two-letter country code, e.g. MW", field)
	case "oneof":
		return fmt.Sprintf("%s must be one of: %s", field, strings.Join(strings.Fields(param), ", "))
	case "min":
		return limit(field, err, "at least")
	case "max":
		return limit(field, err, "at most")
	}
	if param != "" {
		return fmt.Sprintf("%s failed the %s=%s check", field, err.Tag(), param)
	}
	return fmt.Sprintf("%s failed the %s check", field, err.Tag())
}

// limit describes a min/max rule along with what was sent. It counts
// characters for strings, items for lists and the value itself for numbers.
func limit(field string, err validator.FieldError, bound string) string {
	param := err.Param()
	value := reflect.ValueOf(err.Value())
	switch err.Kind() {
	case reflect.String:
		got := utf8.RuneCountInString(value.String())
		return fmt.Sprintf("%s must have %s %s characters (got %d)", field, bound, param, got)
	case reflect.Slice, reflect.Array, reflect.Map:
		return fmt.Sprintf("%s must have %s %s items (got %d)", field, bound, param, value.Len())
	}
	return fmt.Sprintf("%s must be %s %s (got %v)", field, bound, param, err.Value())
}

// snakeCase turns a Go field name such as "AllTestCases" into "all_test_cases"
// to match the JSON names used elsewhere in the message.
func snakeCase(s string) string {
	var b strings.Builder
	for i, r := range s {
		if unicode.IsUpper(r) {
			if i > 0 {
				b.WriteByte('_')
			}
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}

func ValidateTags(tags []string) error {
	for _, tag := range tags {
		if len(tag) > 255 {
			return errors.New("tags should be a maximum of 255 characters long")
		}
		if TagRE.MatchString(tag) {
			continue
		} else {
			return fmt.Errorf("tag '%s' is invalid ", tag)
		}
	}
	return nil
}
