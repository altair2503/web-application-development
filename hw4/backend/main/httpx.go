package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf8"
)

const maxID = math.MaxInt32

type apiError struct {
	Status  int
	Msg     string
	Details map[string]string
}

func (e *apiError) Error() string { return e.Msg }

func badRequest(msg string) error { return &apiError{Status: http.StatusBadRequest, Msg: msg} }
func notFound(what string) error {
	return &apiError{Status: http.StatusNotFound, Msg: what + " not found"}
}
func conflict(msg string) error { return &apiError{Status: http.StatusConflict, Msg: msg} }
func unprocessable(details fieldErrors) error {
	return &apiError{Status: http.StatusUnprocessableEntity, Msg: "validation failed", Details: details}
}

type errorResponse struct {
	Error   string            `json:"error"`
	Details map[string]string `json:"details,omitempty"`
}

func fail(w http.ResponseWriter, err error) {
	var ae *apiError
	if errors.As(err, &ae) {
		writeJSON(w, ae.Status, errorResponse{Error: ae.Msg, Details: ae.Details})
		return
	}
	log.Printf("internal error: %v", err)
	writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal server error"})
}

func respond(w http.ResponseWriter, status int, v any, err error) {
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, status, v)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{Error: message})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		fail(w, badRequest(describeJSONError(err)))
		return false
	}
	if _, err := dec.Token(); err != io.EOF {
		fail(w, badRequest("request body must contain a single JSON object"))
		return false
	}
	return true
}

func describeJSONError(err error) string {
	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	var tooBig *http.MaxBytesError
	switch {
	case errors.Is(err, io.EOF):
		return "request body is required"
	case errors.Is(err, io.ErrUnexpectedEOF), errors.As(err, &syntaxErr):
		return "malformed JSON"
	case errors.As(err, &tooBig):
		return "request body too large"
	case errors.As(err, &typeErr):
		if typeErr.Field == "" {
			return "request body must be a JSON object"
		}
		return fmt.Sprintf("field %q must be %s", typeErr.Field, jsonTypeName(typeErr.Type))
	case strings.HasPrefix(err.Error(), "json: unknown field"):
		return strings.TrimPrefix(err.Error(), "json: ")
	}
	return "invalid JSON body"
}

func jsonTypeName(t reflect.Type) string {
	if t == nil {
		return "a different type"
	}
	switch t.Kind() {
	case reflect.String:
		return "a string"
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return "an integer"
	case reflect.Float32, reflect.Float64:
		return "a number"
	case reflect.Bool:
		return "a boolean"
	}
	return "a different type"
}

func pathID(w http.ResponseWriter, r *http.Request) (int, bool) {
	return pathIDParam(w, r, "id")
}

func pathIDParam(w http.ResponseWriter, r *http.Request, name string) (int, bool) {
	id, err := strconv.Atoi(r.PathValue(name))
	if err != nil || id < 1 || id > maxID {
		fail(w, badRequest("id must be a positive integer"))
		return 0, false
	}
	return id, true
}

func queryInt(r *http.Request, name string, def, min, max int) (int, error) {
	raw := strings.TrimSpace(r.URL.Query().Get(name))
	if raw == "" {
		return def, nil
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < min || v > max {
		return 0, badRequest(fmt.Sprintf("%s must be an integer between %d and %d", name, min, max))
	}
	return v, nil
}

func parsePage(r *http.Request) (limit, offset int, err error) {
	if limit, err = queryInt(r, "limit", 50, 1, 200); err != nil {
		return
	}
	offset, err = queryInt(r, "offset", 0, 0, maxID)
	return
}

type fieldErrors map[string]string

func (f fieldErrors) text(field, value string, max int, required bool) {
	switch {
	case value == "" && required:
		f[field] = "is required"
	case utf8.RuneCountInString(value) > max:
		f[field] = fmt.Sprintf("must be at most %d characters", max)
	}
}

func (f fieldErrors) id(field string, value int) {
	if value < 1 || value > maxID {
		f[field] = "must be a positive integer"
	}
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return strings.TrimSpace(*p)
}

type optInt struct {
	Set   bool
	Value *int
}

func (o *optInt) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		o.Value = nil
		return nil
	}
	var v int
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	o.Value = &v
	return nil
}
