package server

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/SAPPHIR3-ROS3/Solomon/v2026/internal/secureinput"
)

const maxSecretAnswer = 32 << 10

func (a *chatAPI) handleSecretRequests(w http.ResponseWriter, r *http.Request) {
	if !a.webAccessRequestAllowed(w, r) {
		return
	}
	project, chat := r.URL.Query().Get("project"), r.URL.Query().Get("chat")
	if project == "" || chat == "" {
		writeAPIError(w, http.StatusBadRequest, fmt.Errorf("project and chat are required"))
		return
	}
	key := project + "\x00" + chat
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, a.secretRequests.Pending(key))
		return
	}
	var answer struct {
		ID      string `json:"id"`
		Value   string `json:"value"`
		Decline bool   `json:"decline"`
	}
	if err := decodeJSONBody(w, r, &answer, maxSecretAnswer); err != nil {
		writeAPIError(w, http.StatusBadRequest, errors.New("the answer to the secret request is not valid"))
		return
	}
	var secret *secureinput.Secret
	if !answer.Decline {
		var err error
		if secret, err = secureinput.New([]byte(answer.Value)); err != nil {
			writeAPIError(w, http.StatusBadRequest, err)
			return
		}
	}
	if err := a.secretRequests.Answer(key, answer.ID, secret); err != nil {
		writeAPIError(w, http.StatusConflict, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
