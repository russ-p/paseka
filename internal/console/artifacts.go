package console

import (
	"fmt"
	"io"
	"mime"
	"net/http"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/russ-p/paseka/internal/artifacts"
	"github.com/russ-p/paseka/internal/export"
	"github.com/russ-p/paseka/internal/hiveview"
)

func (a *api) handleTraceArtifacts(w http.ResponseWriter, r *http.Request, traceID string) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	ref := strings.TrimSpace(r.URL.Query().Get("ref"))
	if ref != "" {
		view, err := hiveview.GetTraceArtifactContent(a.ctx, traceID, ref)
		if err != nil {
			writeError(w, err)
			return
		}
		if strings.EqualFold(r.URL.Query().Get("format"), "html") && view.Content != "" {
			view.ContentHTML = string(export.FormatMarkdownHTML(view.Content))
		} else if view.Content != "" && strings.HasSuffix(strings.ToLower(ref), ".md") {
			view.ContentHTML = string(export.FormatMarkdownHTML(view.Content))
		}
		writeJSON(w, view)
		return
	}
	list, err := hiveview.ListTraceArtifacts(a.ctx, traceID)
	if err != nil {
		writeError(w, err)
		return
	}
	if list == nil {
		list = []hiveview.ArtifactView{}
	}
	writeJSON(w, list)
}

// handleTraceArtifactDownload streams one comb file as an attachment. The
// inline preview deliberately omits binary and oversized bodies, so this is the
// only way an operator can save exactly the files that need saving. It resolves
// through the artifacts package, so a ref that escapes the comb is refused just
// as the preview refuses it, and it sends the bytes unchanged without the
// preview size cap.
func (a *api) handleTraceArtifactDownload(w http.ResponseWriter, r *http.Request, traceID string) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	ref := strings.TrimSpace(r.URL.Query().Get("ref"))
	if ref == "" {
		writeError(w, fmt.Errorf("artifacts: ref is required"))
		return
	}
	file, canonical, size, err := artifacts.OpenDownload(a.ctx.ColonyRoot, traceID, ref)
	if err != nil {
		writeError(w, err)
		return
	}
	defer file.Close()

	name := attachmentName(canonical)
	w.Header().Set("Content-Type", contentTypeForName(name))
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, file)
}

// attachmentName is the basename of a comb ref, made safe for a quoted header.
// A comb file's name is agent-authored, so quotes, backslashes, and control
// characters are stripped rather than trusted: they would otherwise end the
// header or inject another one.
func attachmentName(ref string) string {
	name := path.Base(filepath.ToSlash(ref))
	name = strings.Map(func(r rune) rune {
		switch {
		case r == '"' || r == '\\':
			return -1
		case r < 0x20 || r == 0x7f:
			return -1
		default:
			return r
		}
	}, name)
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == "/" {
		return "artifact"
	}
	return name
}

// contentTypeForName is extension-based; an unknown extension gets the generic
// binary type rather than an empty header the browser would have to guess at.
func contentTypeForName(name string) string {
	if kind := mime.TypeByExtension(strings.ToLower(filepath.Ext(name))); kind != "" {
		return kind
	}
	return "application/octet-stream"
}
