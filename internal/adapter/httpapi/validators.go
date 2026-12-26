package httpapi

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
)

// ValidatorInfo describes a validator in GET /api/validators, in the shape
// of the public OpenAPI at https://vc.1ed.tech/v3/api-docs (ValidatorInfo).
type ValidatorInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Desc string `json:"desc"`
}

// Validators are the accepted values of validatorId on /api/validate. All
// select the same QTI 3 validation; the QTI version follows from the input or
// from the version parameter.
var Validators = []ValidatorInfo{
	{ID: "Qti30Inspector", Name: "QTI 3.0 Validator", Desc: "Validates QTI 3.0 packages and XML files"},
}

// apiValidators serves GET /api/validators: the accepted validatorId values.
func (s *Server) apiValidators(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, Validators)
}

// filePart returns the multipart field "file". On failure the response has
// been written.
func (s *Server) filePart(w http.ResponseWriter, r *http.Request) (*multipart.Part, bool) {
	body := &headerLimitReader{r: http.MaxBytesReader(w, r.Body, s.opts.MaxPackageSize+multipartOverhead)}
	mr, err := multipartReader(r, body)
	if err != nil {
		writeError(w, http.StatusBadRequest, codeInvalidRequest, "multipart body without a boundary")
		return nil, false
	}
	for {
		body.limit(maxPartHeader)
		part, err := mr.NextPart()
		body.limit(-1)
		if err != nil {
			if isTooLarge(err) || isTimeout(err) {
				writeReadError(w, err, "request is larger than the configured MAX_PACKAGE_SIZE")
				return nil, false
			}
			message := `multipart field "file" is missing`
			if errors.Is(err, errPartHeader) {
				message = fmt.Sprintf("the headers of a part of the multipart body, or the text before its first part, are longer than %d KiB", maxPartHeader>>10)
			}
			writeError(w, http.StatusBadRequest, codeInvalidRequest, message)
			return nil, false
		}
		if part.FormName() == "file" {
			return part, true
		}
		_ = part.Close()
	}
}

// maxPartHeader is the most that may be read to get to the content of a
// part: its headers, and what the multipart reader reads ahead. That reader
// keeps up to 10 MiB of headers in memory otherwise, for every request and
// before any of them has a slot.
const maxPartHeader = 64 << 10

// headerLimitReader is the body of a multipart request, of which no more
// than a number of bytes can be read while a limit is set.
type headerLimitReader struct {
	r    io.Reader
	left int // negative without a limit
}

func (h *headerLimitReader) limit(n int) { h.left = n }

func (h *headerLimitReader) Read(p []byte) (int, error) {
	if h.left < 0 {
		return h.r.Read(p)
	}
	if h.left == 0 {
		return 0, errPartHeader
	}
	n, err := h.r.Read(p[:min(len(p), h.left)])
	h.left -= n
	return n, err
}

var errPartHeader = errors.New("the headers of a part are too long")

// multipartReader reads the multipart body of r from body.
func multipartReader(r *http.Request, body io.Reader) (*multipart.Reader, error) {
	mt, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/form-data" || params["boundary"] == "" {
		return nil, http.ErrNotMultipart
	}
	return multipart.NewReader(body, params["boundary"]), nil
}
