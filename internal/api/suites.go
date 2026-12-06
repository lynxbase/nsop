package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/lynxbase/nsop/internal/importer"
	"github.com/lynxbase/nsop/internal/store"
	"github.com/lynxbase/nsop/internal/suite"
)

// uploadedResult is the answer to POST /suites/results.
type uploadedResult struct {
	ID string `json:"id"`
	// Stored is false when the store held the same result already.
	Stored bool `json:"stored"`
}

// uploadResult stores a suite result directory sent as a gzipped tar
// archive, with the token and limits of run uploads.
func (s *Server) uploadResult(w http.ResponseWriter, r *http.Request) error {
	if err := s.authorizeUpload(w, r); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "nsop-result-upload-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	body := &io.LimitedReader{R: r.Body, N: maxUpload + 1}
	err = importer.Extract(body, tmp)
	var invalid *importer.InvalidBundleError
	switch {
	case err != nil && body.N <= 0:
		return &httpError{http.StatusRequestEntityTooLarge, fmt.Sprintf("archive larger than %d bytes", maxUpload)}
	case errors.As(err, &invalid):
		return badRequest("invalid result directory: %s", strings.Join(invalid.Problems, "; "))
	case err != nil:
		return err
	}
	dir, err := importer.TopDir(tmp, store.ResultFile)
	if errors.As(err, &invalid) {
		return badRequest("invalid result directory: %s", strings.Join(invalid.Problems, "; "))
	} else if err != nil {
		return err
	}
	s.results.Lock()
	a, err := suite.Add(s.imp.Store, dir, false)
	s.results.Unlock()
	var field *suite.FieldError
	switch {
	case errors.Is(err, suite.ErrSlotTaken):
		return &httpError{http.StatusConflict, err.Error() + "; import it with nsop suite import --replace"}
	case errors.As(err, &field):
		return badRequest("invalid result: %s", strings.ReplaceAll(err.Error(), "\n", "; "))
	case err != nil:
		return err
	}
	b, err := json.Marshal(uploadedResult{ID: a.ID, Stored: !a.Existed})
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/json")
	if a.Existed {
		w.WriteHeader(http.StatusOK)
	} else {
		w.WriteHeader(http.StatusCreated)
	}
	w.Write(b)
	return nil
}
