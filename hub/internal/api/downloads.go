package api

import (
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/miese-gg/lan/hub/internal/store"
)

func (s *server) downloadArtifact(w http.ResponseWriter, r *http.Request, _ store.User, _ []byte) {
	header := w.Header()
	header.Set("Accept-Ranges", "bytes")
	hash := r.PathValue("sha256")
	if !pubkeyPattern.MatchString(hash) {
		s.writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	artifact, file, err := s.store.OpenArtifact(r.Context(), hash)
	if errors.Is(err, store.ErrArtifactNotFound) {
		s.writeError(w, http.StatusNotFound, "artifact_not_found")
		return
	}
	if err != nil {
		s.unavailable(w, r, "artifact_unavailable", err)
		return
	}
	defer file.Close()

	start, end, status := int64(0), artifact.Size-1, http.StatusOK
	if ranges := r.Header.Values("Range"); len(ranges) > 0 {
		var valid bool
		if start, end, valid = parseRange(ranges, artifact.Size); !valid {
			s.writeError(w, http.StatusBadRequest, "invalid_request")
			return
		}
		if start > end {
			header.Set("Content-Range", fmt.Sprintf("bytes */%d", artifact.Size))
			s.writeError(w, http.StatusRequestedRangeNotSatisfiable, "range_not_satisfiable")
			return
		}
		status = http.StatusPartialContent
		header.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, artifact.Size))
	}
	if _, err := file.Seek(start, io.SeekStart); err != nil {
		header.Del("Content-Range")
		s.unavailable(w, r, "artifact_unavailable", err)
		return
	}
	length := end - start + 1
	header.Set("Content-Type", artifact.MIME)
	header.Set("Content-Length", strconv.FormatInt(length, 10))
	header.Set("ETag", `"`+hash+`"`)
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Content-Disposition", "attachment")
	w.WriteHeader(status)
	if _, err := io.CopyN(w, file, length); err != nil {
		// The status is already sent; the client notices the missing bytes.
		s.log.Debug("download stopped", "error", err)
	}
}

// parseRange returns the first and last byte of a single range. start > end means that the
// range is well-formed but outside the file.
func parseRange(headers []string, size int64) (start, end int64, valid bool) {
	if len(headers) != 1 {
		return 0, 0, false
	}
	spec, found := strings.CutPrefix(strings.TrimSpace(headers[0]), "bytes=")
	first, last, dash := strings.Cut(spec, "-")
	if !found || !dash || first == "" && last == "" || strings.Trim(first+last, "0123456789") != "" {
		return 0, 0, false
	}
	// Numbers beyond int64 are certainly beyond the end of the file.
	number := func(digits string) int64 {
		value, err := strconv.ParseInt(digits, 10, 64)
		if err != nil {
			return math.MaxInt64
		}
		return value
	}
	switch {
	case first == "":
		return max(0, size-number(last)), size - 1, true
	case last == "":
		return number(first), size - 1, true
	}
	return number(first), min(number(last), size-1), true
}
