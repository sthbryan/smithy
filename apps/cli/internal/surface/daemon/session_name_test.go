package daemon

import (
	"context"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/usage"
)

func TestCleanName(t *testing.T) {
	for in, want := range map[string]string{
		"Saludo":                               "Saludo",
		" \"Nueva web de recetas.\"\n":         "Nueva web de recetas",
		"**Login fails on Safari**":            "Login fails on Safari",
		"Hola, soy Claude.\n¿En qué te ayudo?": "",
		"I cannot do that because the message does not say what it is about": "",
		"": "",
	} {
		if got := cleanName(in); got != want {
			t.Errorf("cleanName(%q) = %q, want %q", in, got, want)
		}
	}
}

type namer struct{ Runner }

func (namer) Side(_ context.Context, prompt string, e Emit) (string, error) {
	if !strings.Contains(prompt, "<message>\nhola\n</message>") {
		return "", errNoSide
	}
	e.Usage(usage.Usage{Input: 900, Output: 4})
	return "Saludo\n", nil
}

func TestANewSessionGetsAName(t *testing.T) {
	sv, url, _ := sessionTest(t, func(context.Context, string, []Exchange, Emit) (string, error) { return "ok", nil })
	sv.Names = true
	made := sv.Runners
	sv.Runners = func(agent, model, dir, sdir string) (Runner, error) {
		r, err := made(agent, model, dir, sdir)
		return namer{r}, err
	}
	title := func(id string) (string, *usage.Usage) {
		for _, s := range sv.Sessions() {
			if s.ID == id {
				return s.Title, s.Usage
			}
		}
		return "", nil
	}
	start := func(msg string) string {
		code, m := post(t, url+"/v1/sessions", `{"agent":"claude","dir":"`+t.TempDir()+`","message":"`+msg+`"}`)
		if code != 201 {
			t.Fatalf("start: %d %v", code, m)
		}
		return m["id"].(string)
	}
	id := start("hola")
	waitFor(t, func() bool { got, _ := title(id); return got == "Saludo" })
	if _, u := title(id); u == nil || u.Output != 4 || u.Context != 0 {
		t.Errorf("what the name cost counts, and is not the context of the chat: %+v", u)
	}
	again, err := New(sv.st, testToken, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range again.Sessions() {
		if s.ID == id && s.Title != "Saludo" {
			t.Errorf("after a restart the title is %q", s.Title)
		}
	}
	head := start("# Fix the login")
	other := start("otra cosa") // this one the model does not name
	waitStatus(t, sv, head, StatusDone)
	waitStatus(t, sv, other, StatusDone)
	for id, want := range map[string]string{head: "Fix the login", other: "otra cosa"} {
		if got, _ := title(id); got != want {
			t.Errorf("title %q, want %q", got, want)
		}
	}
	waitFor(t, func() bool { return len(nameSlots) == 0 })
}

func TestAQuestionFromAnotherBotIsNamedByTheQuestion(t *testing.T) {
	msg := "# hola\n\nThe bot luis asks you this.\n<question from=\"luis\">\nhola\n</question>"
	if got := subject(msg, "session:s-1"); got != "hola" {
		t.Errorf("subject %q", got)
	}
	if got := subject(msg, ""); got != msg { // a person can write the same words
		t.Errorf("subject %q", got)
	}
}
