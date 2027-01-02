package api

// Aloud is POST /v1/speech: a few sentences in English to be read by the voice that is part of Smithy.
type Aloud struct {
	Text string `json:"text"`
}

// Voiced answers it: 16-bit little-endian samples of one channel, Rate a second. Error says why there are none.
type Voiced struct {
	Sound []byte `json:"sound,omitempty"`
	Rate  int    `json:"rate,omitempty"`
	Error string `json:"error,omitempty"`
}
