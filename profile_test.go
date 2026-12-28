package main

import (
	"bytes"
	tea "github.com/charmbracelet/bubbletea"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func setup(t *testing.T) {
	old := root
	root = t.TempDir()
	t.Cleanup(func() { root = old })
	if e := os.Mkdir(filepath.Join(root, "profiles"), 0700); e != nil {
		t.Fatal(e)
	}
}
func TestCLI(t *testing.T) {
	setup(t)
	run := func(args ...string) {
		t.Helper()
		c := commands()
		c.SetArgs(args)
		if e := c.Execute(); e != nil {
			t.Fatal(e)
		}
	}
	run("profile", "new", "Demo")
	run("profile", "set", "Demo", "--slot", "8", "--text", "Äü", "--blink", "--speed", "8", "--effect", "freeze")
	p, e := load("Demo")
	if e != nil {
		t.Fatal(e)
	}
	b, e := p.compile()
	if e != nil {
		t.Fatal(e)
	}
	data, e := b.packet()
	if e != nil || len(data) != 86 || data[6] != 128 || data[15] != 0x74 || data[31] != 2 {
		t.Fatal(data, e)
	}
	var sink bytes.Buffer
	if transmit(&sink, data) != nil || !bytes.Equal(sink.Bytes(), data) {
		t.Fatal("transfer")
	}
	run("profile", "import", "examples/new-year.yaml")
	q, e := load("new-year")
	if e != nil || len(q.Messages) != 5 {
		t.Fatal(q, e)
	}
	original, _ := read("examples/new-year.yaml")
	if !reflect.DeepEqual(original, q) {
		t.Fatal(q)
	}
	if q.save(path("Demo"), true) == nil {
		t.Fatal("overwritten")
	}
	if _, e = load("../demo"); e == nil {
		t.Fatal("invalid path")
	}
}
func TestInvalid(t *testing.T) {
	for _, m := range []Message{{Slot: 9, Text: "x"}, {Slot: 1, Text: "A", Speed: 9}, {Slot: 1, Text: "🙂"}, {Slot: 1, Text: "a", Effect: "bad"}, {Slot: 1, Text: strings.Repeat("x", 739)}} {
		if _, err := (Profile{Messages: []Message{m}}).compile(); err == nil {
			t.Fatal(m)
		}
	}
	m := Message{Slot: 1, Text: strings.Repeat("a", 400)}
	for _, i := range []int{1, 2} {
		if _, err := (Profile{Messages: []Message{m, {Slot: i, Text: m.Text}}}).compile(); err == nil {
			t.Fatal("duplicate or oversized")
		}
	}
}
func TestEditor(t *testing.T) {
	setup(t)
	e := editor{slot: 1, unsaved: true}
	for _, k := range []string{"e", "Hello", "enter", "b", "J", "s", "demo", "enter"} {
		key := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		if k == "enter" {
			key.Type = tea.KeyEnter
		}
		model, _ := e.Update(key)
		e = model.(editor)
	}
	p, err := load("demo")
	if err != nil || !p.get(2).Blink || p.get(2).Text != "Hello" {
		t.Fatal(p, err, e.status)
	}
	b, _ := p.get(2).build()
	if !strings.Contains(render(b, 0), "█") || strings.Contains(render(b, 7), "█") {
		t.Fatal("blink")
	}
}
