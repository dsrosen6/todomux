package httpserver

// LogServerError logs msg as h does one of [http.Server]'s own.
func LogServerError(h *Handler, msg string) { errorLog(h.log).Print(msg) }
