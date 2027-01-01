package server

import (
	"net/http"

	"solomon/internal/logging"
)

func handleNotifications(w http.ResponseWriter, r *http.Request) {
	page, err := logging.ReadNotificationPage(r.URL.Query().Get("before"))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, page)
}
