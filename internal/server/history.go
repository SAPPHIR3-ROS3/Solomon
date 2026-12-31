package server

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/chatstore"
)

func (a *chatAPI) writeHistoryPage(w http.ResponseWriter, r *http.Request, project, chat string) {
	query := r.URL.Query()
	snapshot, err := strconv.Atoi(query.Get("snapshot"))
	before, parseErr := strconv.Atoi(query.Get("before"))
	if err != nil || parseErr != nil || snapshot < 0 || before < -1 {
		writeAPIError(w, http.StatusBadRequest, errors.New("invalid history cursor"))
		return
	}
	for ; snapshot >= 0; snapshot-- {
		sess, err := chatstore.ReadArchiveView(project, chat, snapshot)
		if err != nil {
			status := http.StatusInternalServerError
			if errors.Is(err, os.ErrNotExist) {
				status = http.StatusNotFound
			}
			writeAPIError(w, status, err)
			return
		}
		if snapshot >= len(sess.UncompactedRaw) {
			writeAPIError(w, http.StatusBadRequest, errors.New("unknown snapshot"))
			return
		}
		archive := archiveMessagesForDisplay(sess.UncompactedRaw, snapshot)
		end := len(archive)
		if before >= 0 {
			end = min(end, before)
		}
		before = -1
		start, count := end, 0
		for start > 0 {
			message := archive[start-1]
			if !isHiddenSessionMessage(message) && !isCompactionSummaryMessage(message) {
				if count == 12 {
					break
				}
				count++
			}
			start--
		}
		if count == 0 {
			continue
		}
		page := make([]apiMessage, 0, count)
		estimate := messageContextEstimator(archive)
		active := a.runActive(project + "\x00" + chat)
		for i := start; i < end; i++ {
			id := fmt.Sprintf("m-archive-%d-%d", snapshot, i)
			if message, ok := apiMessageFromSession(project, sess.ID, archive[i], archive, i, sess.ImageFiles, active, id, estimate); ok {
				page = append(page, message)
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"messages": page, "hasMore": start > 0 || snapshot > 0})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"messages": []apiMessage{}, "hasMore": false})
}
