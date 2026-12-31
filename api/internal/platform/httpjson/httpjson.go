// Package httpjson has helpers to read and write JSON in the handlers.
// Every module shares it so responses have the same shape.
package httpjson

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
)

// maxBodySize limits a request body to 1 MB so nobody can send a huge JSON
// and fill the server's memory.
const maxBodySize = 1 << 20

// Error is the shape of every error response of the API:
//
//	{"code": "duplicate_sku", "message": "a product with that SKU already exists"}
//
// "code" is fixed and the frontend can read it (it translates it with i18n);
// "message" is for people reading logs or the raw API. "details" lists the
// invalid fields when the error is a validation one, each with a problem code
// ({"sku": "required"}) that the frontend also translates.
type Error struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Details map[string]string `json:"details,omitempty"`
}

// Write responds with the status code and the value turned into JSON.
func Write(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		// The status code was already sent, so all that is left is the log.
		log.Printf("httpjson: writing response: %v", err)
	}
}

// WriteError responds with an error shaped like Error.
func WriteError(w http.ResponseWriter, status int, code, message string) {
	Write(w, status, Error{Code: code, Message: message})
}

// Decode reads the request's JSON body into dst.
// It rejects fields that do not exist in dst (so a typo like "nme" does not
// slip through silently) and bodies with more than one JSON object.
func Decode(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodySize)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("the body is not valid JSON: %w", err)
	}
	// If something is left after the first object, the body is malformed.
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("the body must have a single JSON object")
	}
	return nil
}
