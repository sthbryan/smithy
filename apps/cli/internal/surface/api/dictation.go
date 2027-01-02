package api

// Dictation is GET /v1/dictation: whether the message box has a microphone, and what writes down what one says.
type Dictation struct {
	// On is dictation.enabled, and false for a device that may only read.
	On bool `json:"on"`
	// Language is dictation.language: auto, or one of Choices, the ones to choose from with this engine. Languages are the
	// ones TinyASR knows.
	Language  string   `json:"language"`
	Languages []string `json:"languages"`
	Choices   []string `json:"choices"`
	// Speaks is the code of you.language when it is one of Languages, "" when not: an engine that has to be told one
	// language takes it.
	Speaks string `json:"speaks"`
	// Engine is dictation.engine: auto, hex, tinyasr, mac, whistle, bloodasr, server or command. Next is the one that will be asked,
	// "" when Hex or TinyASR is not there yet; the others say themselves what they lack. mac is the Mac app's own: the
	// daemon cannot ask it.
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
	// Whistle is the other engine that Smithy downloads.
	Whistle DictationPack `json:"whistle"`
	// BloodASR is one more, on trial. It gets one file for each language one talks in.
	BloodASR DictationPack `json:"bloodasr"`
	// Server and Command are the person's own. Editable says that this caller may change them: only with the token of the
	// machine they are on.
	Server   DictationServer  `json:"server"`
	Command  DictationCommand `json:"command"`
	Editable bool             `json:"editable"`
	// Seconds is the longest one can talk at once.
	Seconds int `json:"seconds"`
	// Cue is how loud the sound is when the microphone starts and stops, 0 to 100 (ui.sounds and its family).
	Cue int `json:"cue"`
}

// DictationPack is an engine that Smithy downloads: the languages it knows, whether it is there, and its download.
type DictationPack struct {
	Languages []string `json:"languages"`
	// Wants are those of them that it gets or has now, when it does not get all at once.
	Wants []string `json:"wants,omitempty"`
	Ready bool     `json:"ready"`
	Busy  bool     `json:"busy"`
	Got   int64    `json:"got"`
	Size  int64    `json:"size"`
	Error string   `json:"error"`
}

// DictationServer is a speech server of the form OpenAI's has. Key says that one is stored, never which. Goes is where
// the sound goes: here (the machine of the daemon), network (the person's own), or the name of the host; "" without
// an address.
type DictationServer struct {
	URL   string `json:"url"`
	Model string `json:"model"`
	Key   bool   `json:"key"`
	Goes  string `json:"goes"`
}

// DictationCommand is a program that writes down speech, with its arguments. Why is what keeps it from being run, "" when
// nothing does.
type DictationCommand struct {
	Line string `json:"line"`
	Why  string `json:"why"`
}

// DictationModels is GET /v1/dictation/models: the ones the speech server says it has, or why it does not say.
type DictationModels struct {
	Models []string `json:"models"`
	Error  string   `json:"error,omitempty"`
}

// DictationChange is PUT /v1/dictation; what it leaves out stays, and "" takes the server, its model, its key or the
// command away.
type DictationChange struct {
	On       *bool   `json:"on,omitempty"`
	Language *string `json:"language,omitempty"`
	Engine   *string `json:"engine,omitempty"`
	Server   *string `json:"server,omitempty"`
	Model    *string `json:"model,omitempty"`
	Key      *string `json:"key,omitempty"`
	Command  *string `json:"command,omitempty"`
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
