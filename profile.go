package main

import (
	"fmt"
	"github.com/spf13/viper"
	"gopkg.in/yaml.v3"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

type Profile struct {
	Name       string
	Brightness int
	Messages   []Message
}
type Message struct {
	Slot      int
	Text      string `yaml:"text,omitempty"`
	Animation string `yaml:"animation,omitempty"`
	Effect    string `yaml:"effect,omitempty"`
	Speed     int    `yaml:"speed,omitempty"`
	Blink     bool
	Border    bool
}

var effects = []string{"left", "right", "up", "down", "freeze", "animation", "snow", "volume", "laser"}

func (m Message) build() (badgeMessage, error) {
	var b badgeMessage
	switch m.Animation {
	case "":
		n := utf8.RuneCountInString(m.Text)
		if n == 0 || n > 738 {
			return b, fmt.Errorf("expected 1–738 characters")
		}
		b.Canvas = newCanvas(uint16(n))
		i := 0
		for _, r := range m.Text {
			glyph := letterFromRune(r)
			if r == 0 || glyph == nil {
				return b, fmt.Errorf("unsupported character %q", r)
			}
			b.Canvas.setLetter(i, glyph)
			i++
		}
		b.Speed = 4
	case "rocket":
		b = wholeRocket()
	case "explosion":
		b = explosion()
	default:
		return b, fmt.Errorf("unknown animation %q", m.Animation)
	}
	if m.Animation != "" && m.Text != "" {
		return b, fmt.Errorf("choose either animation or text")
	}
	if m.Effect != "" {
		i := slices.Index(effects, m.Effect)
		if i < 0 {
			return b, fmt.Errorf("unknown effect %q", m.Effect)
		}
		b.Effect = badgeEffect(i)
	}
	if m.Speed < 0 || m.Speed > 8 {
		return b, fmt.Errorf("speed must be 1–8")
	}
	if m.Speed != 0 {
		b.Speed = uint8(m.Speed)
	}
	b.Blink = m.Blink
	b.Frame = m.Border
	return b, nil
}
func (p Profile) compile() (Badge, error) {
	var b Badge
	if p.Brightness < 0 || p.Brightness > 255 {
		return b, fmt.Errorf("brightness must be 0–255")
	}
	b.Brightness = uint8(p.Brightness)
	for _, m := range p.Messages {
		if m.Slot < 1 || m.Slot > 8 || b.Messages[m.Slot-1].Canvas.Length != 0 {
			return b, fmt.Errorf("invalid or duplicate slot %d", m.Slot)
		}
		v, e := m.build()
		if e != nil {
			return b, fmt.Errorf("slot %d: %w", m.Slot, e)
		}
		b.setMessage(uint8(m.Slot-1), v)
	}
	_, e := b.packet()
	return b, e
}
func (p Profile) get(i int) Message {
	for _, m := range p.Messages {
		if m.Slot == i {
			return m
		}
	}
	return Message{Slot: i}
}
func (p *Profile) put(m Message) {
	p.Messages = slices.DeleteFunc(p.Messages, func(x Message) bool { return x.Slot == m.Slot })
	if m.Text != "" || m.Animation != "" {
		p.Messages = append(p.Messages, m)
	}
	slices.SortFunc(p.Messages, func(a, b Message) int { return a.Slot - b.Slot })
}

var root string

func valid(s string) bool {
	return s != "" && s[0] != '.' && strings.TrimSpace(s) == s && !strings.ContainsAny(s, "/\\") && !strings.ContainsFunc(s, func(r rune) bool { return r < 32 || r == 127 })
}
func path(s string) string { return filepath.Join(root, "profiles", s+".yaml") }
func names() []string {
	var out []string
	entries, _ := os.ReadDir(filepath.Join(root, "profiles"))
	for _, f := range entries {
		if s, ok := strings.CutSuffix(f.Name(), ".yaml"); ok && valid(s) {
			out = append(out, s)
		}
	}
	return out
}
func read(file string) (Profile, error) {
	var p Profile
	v := viper.New()
	v.SetConfigFile(file)
	v.SetConfigType("yaml")
	if e := v.ReadInConfig(); e != nil {
		return p, e
	}
	if e := v.UnmarshalExact(&p); e != nil {
		return p, e
	}
	if !valid(p.Name) {
		return p, fmt.Errorf("invalid profile name")
	}
	_, e := p.compile()
	return p, e
}
func load(s string) (Profile, error) {
	if !valid(s) {
		return Profile{}, fmt.Errorf("invalid name")
	}
	p, e := read(path(s))
	if e == nil {
		p.Name = s
	}
	return p, e
}
func write(file string, data []byte, create bool) error {
	f, e := os.CreateTemp(filepath.Dir(file), ".badge-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(data)
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	if create {
		return os.Link(f.Name(), file)
	}
	return os.Rename(f.Name(), file)
}
func (p Profile) save(file string, create bool) error {
	if !valid(p.Name) {
		return fmt.Errorf("invalid name")
	}
	if _, e := p.compile(); e != nil {
		return e
	}
	data, e := yaml.Marshal(p)
	if e != nil {
		return e
	}
	return write(file, data, create)
}
