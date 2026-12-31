package api

// Dictation is GET /v1/dictation: whether the message box has a microphone, and what writes down what one says.
type Dictation struct {
	// On is dictation.enabled, and false for a device that may only read.
	On bool `json:"on"`
	// Language is dictation.language: auto, or one of Languages, which smithy's own engine knows.
	Language  string   `json:"language"`
	Languages []string `json:"languages"`
	// Hex says that machine has Hex, which is asked first; Ready that smithy's own engine is downloaded.
	Hex   bool `json:"hex"`
	Ready bool `json:"ready"`
	// Busy says the engine is downloading: Got of Size bytes are here. Error is why the last download failed.
	Busy  bool   `json:"busy"`
	Got   int64  `json:"got"`
	Size  int64  `json:"size"`
	Error string `json:"error"`
	// Seconds is the longest one can talk at once.
	Seconds int `json:"seconds"`
}

// DictationChange is PUT /v1/dictation; what it leaves out stays.
type DictationChange struct {
	On       *bool   `json:"on,omitempty"`
	Language *string `json:"language,omitempty"`
}

// Said is POST /v1/dictation: the sound, 16-bit little-endian samples of one channel, 16000 a second.
type Said struct {
	Sound []byte `json:"sound"`
}

// Written answers it: the words, "" when none were heard. With 409, NoEngine says that the engine has to be
// downloaded first (POST /v1/dictation/engine).
type Written struct {
	Text     string `json:"text"`
	NoEngine bool   `json:"no_engine,omitempty"`
	Error    string `json:"error,omitempty"`
}
