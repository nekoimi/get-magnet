package api

import (
	"net/http"

	"github.com/gorilla/mux"
	"github.com/nekoimi/get-magnet/internal/translation"
)

func (h handler) translation(api *mux.Router) {
	api.HandleFunc("/translation", func(w http.ResponseWriter, r *http.Request) {
		result(w, h.Runner.TranslationStatus(), nil)
	}).Methods("GET")
	api.HandleFunc("/translation/test", func(w http.ResponseWriter, r *http.Request) {
		if !h.Runner.TranslationStatus().Enabled {
			result(w, nil, translation.ErrDisabled)
			return
		}
		text, e := h.Runner.Translator.Translate(r.Context(), "Hello, world!")
		result(w, text, e)
	}).Methods("POST")
}
