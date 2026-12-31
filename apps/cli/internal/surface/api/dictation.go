package api

// Dictation is GET /v1/dictation: whether the message box has a microphone, and what writes down what one says.
type Dictation struct {
	// On is dictation.enabled, and false for a device that may only read.
	On bool `json:"on"`
	// Language is dictation.language: auto, or one of Languages, which smithy's own engine knows.
	Language  string   `json:"language"`
	Languages []string `json:"languages"`
	// Speaks is the code of you.language when it is one of Languages, "" when not: an engine that has to be told one
	// language takes it.
	Speaks string `json:"speaks"`
	// Engine is dictation.engine: auto, hex, tinyasr or mac. Next is the one that will be asked, "" when it is not there
	// yet. mac is the Mac app's own: the daemon cannot ask it.
	Engine string `json:"engine"`
	Next   string `json:"next"`
	// Hex says that machine has a Hex that can be asked; HexVersion is what it has, and HexWhy why it cannot be asked.
	Hex        bool   `json:"hex"`
	HexVersion string `json:"hex_version"`
	HexWhy     string `json:"hex_why"`
	// Ready says that TinyASR, smithy's own, is downloaded.
	Ready bool `json:"ready"`
	// Busy says the engine is downloading: Got of Size bytes are here. Error is why the last download failed.
	Busy  bool   `json:"busy"`
	Got   int64  `json:"got"`
	Size  int64  `json:"size"`
	Error string `json:"error"`
	// Seconds is the longest one can talk at once.
	Seconds int `json:"seconds"`
	// Cue is how loud the sound is when the microphone starts and stops, 0 to 100 (ui.sounds and its family).
	Cue int `json:"cue"`
}

// DictationChange is PUT /v1/dictation; what it leaves out stays.
type DictationChange struct {
	On       *bool   `json:"on,omitempty"`
	Language *string `json:"language,omitempty"`
	Engine   *string `json:"engine,omitempty"`
}

// Said is POST /v1/dictation: the sound, 16-bit little-endian samples of one channel, 16000 a second. Engine is who is
// to write down this one, when not the one of the settings.
type Said struct {
	Sound  []byte `json:"sound"`
	Engine string `json:"engine,omitempty"`
}

// Written answers it: the words, "" when none were heard, and the name of the engine that wrote them down. Note says that
// another one failed first, and why. With 409, NoEngine says that the engine has to be downloaded first (POST
// /v1/dictation/engine).
type Written struct {
	Text     string `json:"text"`
	Engine   string `json:"engine,omitempty"`
	Note     string `json:"note,omitempty"`
	NoEngine bool   `json:"no_engine,omitempty"`
	Error    string `json:"error,omitempty"`
}
