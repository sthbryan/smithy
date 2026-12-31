package api

// LocalPage is GET /v1/localpage: whether a page served on this machine can be shown in a frame of the app. State is
// "ok", "down" (nothing answers there), "refuses" (it lets no other page show it), "leaves" (it goes on to another
// site), "cert" (its certificate is not trusted) or "" (it did not answer in time: it may still come).
type LocalPage struct {
	State string `json:"state"`
}
