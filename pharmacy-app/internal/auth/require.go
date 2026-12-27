package auth

import "net/http"

// Require runs fn only for a logged-in user, passing their pharmacy id.
func (h *Handler) Require(fn func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("session")
		if err != nil {
			fail(w, 401, "Please log in again.")
			return
		}
		var id *string
		if err := h.DB.QueryRow(r.Context(), "SELECT auth_session($1)", digest(c.Value)).Scan(&id); err != nil {
			serverError(w, err)
			return
		}
		if id == nil {
			fail(w, 401, "Please log in again.")
			return
		}
		fn(w, r, *id)
	}
}
