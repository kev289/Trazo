// HTTP layer of the spreadsheet import and export. Every route is for admins.
package sheets

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"time"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/platform/httpjson"
)

type Handler struct {
	svc  *Service
	repo *Repo
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc, repo: svc.repo}
}

func (h *Handler) Register(mux *http.ServeMux) {
	admin := func(fn http.HandlerFunc) http.HandlerFunc { return auth.RequireRole(auth.RoleAdmin, fn) }
	mux.HandleFunc("POST /imports/products/preview", admin(h.preview))
	mux.HandleFunc("POST /imports/products", admin(h.importProducts))
	mux.HandleFunc("GET /exports/products", admin(h.exportProducts))
	mux.HandleFunc("GET /exports/movements", admin(h.exportMovements))
}

// readFile reads the multipart field "file". A file over MaxFileSize is a 413.
func readFile(w http.ResponseWriter, r *http.Request) (string, []byte, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxFileSize+64<<10)
	file, header, err := r.FormFile("file")
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			httpjson.WriteError(w, http.StatusRequestEntityTooLarge, "file_too_large", "the file is larger than 5 MB")
		} else {
			respondError(w, &ValidationError{Fields: map[string]string{"file": "required"}})
		}
		return "", nil, false
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, MaxFileSize+1))
	if err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "unreadable_file", ErrUnreadableFile.Error())
		return "", nil, false
	}
	if len(data) > MaxFileSize {
		httpjson.WriteError(w, http.StatusRequestEntityTooLarge, "file_too_large", "the file is larger than 5 MB")
		return "", nil, false
	}
	return header.Filename, data, true
}

// POST /imports/products/preview (multipart: file)
func (h *Handler) preview(w http.ResponseWriter, r *http.Request) {
	name, data, ok := readFile(w, r)
	if !ok {
		return
	}
	p, err := h.svc.Preview(name, data)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, p)
}

// POST /imports/products (multipart: file, options, dry_run, skip_invalid)
//
// options is the JSON of Options. With dry_run=true only the check runs.
// 201 when something was written; 200 for a check or a file with nothing to
// write. 409 "import_has_problems" (with the same result) when some rows fail
// and skip_invalid is not set.
func (h *Handler) importProducts(w http.ResponseWriter, r *http.Request) {
	session, ok := auth.SessionFrom(r.Context())
	if !ok || session.UserID == uuid.Nil {
		httpjson.WriteError(w, http.StatusUnauthorized, "no_session", auth.ErrNoSession.Error())
		return
	}
	name, data, ok := readFile(w, r)
	if !ok {
		return
	}
	var opts Options
	if raw := r.FormValue("options"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &opts); err != nil {
			httpjson.WriteError(w, http.StatusBadRequest, "invalid_json", "options is not valid JSON")
			return
		}
	}
	dryRun := r.FormValue("dry_run") == "true"
	skip := r.FormValue("skip_invalid") == "true"

	res, err := h.svc.Import(r.Context(), session.OrgID, session.UserID, name, data, opts, dryRun, skip)
	if errors.Is(err, ErrHasProblems) {
		httpjson.Write(w, http.StatusConflict, map[string]any{
			"code": "import_has_problems", "message": err.Error(), "result": res,
		})
		return
	}
	if err != nil {
		respondError(w, err)
		return
	}
	status := http.StatusOK
	if res.Applied {
		status = http.StatusCreated
	}
	httpjson.Write(w, status, res)
}

// GET /exports/products?format=xlsx|csv&lang=es|en&site_id=&tz=
func (h *Handler) exportProducts(w http.ResponseWriter, r *http.Request) {
	session, _ := auth.SessionFrom(r.Context())
	opts, ok := exportOptions(w, r)
	if !ok {
		return
	}
	f, err := h.repo.ExportProducts(r.Context(), session.OrgID, opts)
	if err != nil {
		respondError(w, err)
		return
	}
	download(w, f)
}

// GET /exports/movements?format=&lang=&site_id=&from=&to=&tz=
func (h *Handler) exportMovements(w http.ResponseWriter, r *http.Request) {
	session, _ := auth.SessionFrom(r.Context())
	opts, ok := exportOptions(w, r)
	if !ok {
		return
	}
	f, err := h.repo.ExportMovements(r.Context(), session.OrgID, opts)
	if err != nil {
		respondError(w, err)
		return
	}
	download(w, f)
}

func exportOptions(w http.ResponseWriter, r *http.Request) (ExportOptions, bool) {
	q := r.URL.Query()
	opts := ExportOptions{Format: q.Get("format"), Lang: q.Get("lang"), Location: time.UTC}
	fields := map[string]string{}
	if v := q.Get("site_id"); v != "" {
		if id, err := uuid.Parse(v); err == nil {
			opts.SiteID = &id
		} else {
			fields["site_id"] = "invalid_id"
		}
	}
	for name, dst := range map[string]**time.Time{"from": &opts.From, "to": &opts.To} {
		if v := q.Get(name); v != "" {
			if t, err := time.Parse(time.RFC3339, v); err == nil {
				*dst = &t
			} else {
				fields[name] = "invalid_date"
			}
		}
	}
	if tz := q.Get("tz"); tz != "" {
		if loc, err := time.LoadLocation(tz); err == nil {
			opts.Location = loc
		} else {
			fields["tz"] = "invalid_time_zone"
		}
	}
	if opts.Format != FormatXLSX && opts.Format != FormatCSV {
		fields["format"] = "invalid_format"
	}
	if len(fields) > 0 {
		respondError(w, &ValidationError{Fields: fields})
		return opts, false
	}
	return opts, true
}

func download(w http.ResponseWriter, f File) {
	w.Header().Set("Content-Type", f.ContentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, f.Name, url.PathEscape(f.Name)))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(f.Body); err != nil {
		log.Printf("sheets: writing export: %v", err)
	}
}

func respondError(w http.ResponseWriter, err error) {
	var valErr *ValidationError
	switch {
	case errors.As(err, &valErr):
		httpjson.Write(w, http.StatusBadRequest, httpjson.Error{Code: "invalid_input", Message: "some fields have problems", Details: valErr.Fields})
	case errors.Is(err, ErrUnsupportedFile):
		httpjson.WriteError(w, http.StatusBadRequest, "unsupported_file", err.Error())
	case errors.Is(err, ErrUnreadableFile):
		httpjson.WriteError(w, http.StatusBadRequest, "unreadable_file", err.Error())
	case errors.Is(err, ErrEmptyFile):
		httpjson.WriteError(w, http.StatusBadRequest, "empty_file", err.Error())
	case errors.Is(err, ErrTooManyRows):
		httpjson.WriteError(w, http.StatusBadRequest, "too_many_rows", err.Error())
	case errors.Is(err, ErrConflict):
		httpjson.WriteError(w, http.StatusConflict, "import_conflict", err.Error())
	default:
		log.Printf("sheets: unexpected error: %v", err)
		httpjson.WriteError(w, http.StatusInternalServerError, "internal_error", "something went wrong, try again")
	}
}
