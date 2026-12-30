package api

// Uninstall is GET /v1/uninstall: what `smithy uninstall` finds on this computer. The plan is made in
// one place (internal/install/uninstall); every client draws this one.
type Uninstall struct {
	Items []UninstallItem `json:"items"`
	Stays []UninstallStay `json:"stays"`
	// Home is ~/.smithy; HomeKept says why "everything" would still leave it, "" when it goes too.
	Home     string `json:"home"`
	HomeKept string `json:"home_kept"`
	// Serve is the address tailscale serve sends to smithy, "" when it sends none.
	Serve string `json:"serve"`
	// Refused is why smithy cannot remove itself here, "" when it can.
	Refused string `json:"refused"`
	// Working is how many sessions stop; Busy says something works, a session or not.
	Working int  `json:"working"`
	Busy    bool `json:"busy"`
}

// UninstallItem is one thing that goes. Yours marks what goes only with everything.
type UninstallItem struct {
	What  string `json:"what"`
	Path  string `json:"path"`
	Size  int64  `json:"size"`
	Yours bool   `json:"yours"`
}

// UninstallStay is something of smithy's that another program has to remove, and how.
type UninstallStay struct {
	What string `json:"what"`
	How  string `json:"how"`
	// Command says How is a command to type, else a sentence.
	Command bool `json:"command"`
}

// UninstallRequest is POST /v1/uninstall. Force goes on while sessions work.
type UninstallRequest struct {
	Everything bool `json:"everything"`
	StopServe  bool `json:"stop_serve"`
	Force      bool `json:"force"`
}

// UninstallStarted answers it: smithy is going. Log is where it writes what it could not remove; the
// file goes too when there was nothing.
type UninstallStarted struct {
	Log string `json:"log"`
}
