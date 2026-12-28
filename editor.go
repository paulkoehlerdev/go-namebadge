package main

import (
	"fmt"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/sstallion/go-hid"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func render(b badgeMessage, t int) string {
	var out strings.Builder
	w, _ := b.Canvas.size()
	step := t * int(b.Speed) / 4
	for y := 0; y < 11; y++ {
		for x := 0; x < 44; x++ {
			u, v := x, y
			switch b.Effect {
			case Left:
				u = (x + step) % (w + 44)
			case Right:
				u = (x + w + 44 - step%(w+44)) % (w + 44)
			case Up:
				v = (y + step) % 11
			case Down:
				v = (y + 11 - step%11) % 11
			case Animation:
				if w >= 48 {
					u += 48 * ((step / 3) % (w / 48))
				}
			case Snow:
				v = y - max(0, 11-(step+11)%24)
			case Laser:
				if x > (step+44)%60 {
					u = w
				}
			case Volume:
				if y < 10-(step+10)%16 {
					u = w
				}
			}
			on := u < w && v >= 0 && b.Canvas.Data[(u/8)*11+v]&(128>>(u%8)) != 0
			if b.Frame && (x == 0 || x == 43 || y == 0 || y == 10) {
				on = true
			}
			if on && (!b.Blink || t%10 < 6) {
				out.WriteString("█")
			} else {
				out.WriteString("·")
			}
		}
		out.WriteByte('\n')
	}
	return out.String()
}

type editor struct {
	p                           Profile
	slot, t                     int
	mode, input, status, device string
	dirty, unsaved              bool
	list                        []string
	index                       int
}
type tick time.Time

func pulse() tea.Cmd {
	return tea.Tick(90*time.Millisecond, func(t time.Time) tea.Msg { return tick(t) })
}
func (e editor) Init() tea.Cmd { return pulse() }
func (e *editor) selectProfile(p Profile) {
	e.p = p
	e.dirty = false
	e.unsaved = false
	e.slot = 1
	e.t = 0
	if err := write(filepath.Join(root, "last"), []byte(p.Name), false); err != nil {
		e.status = err.Error()
	}
}
func edit(a []string) error {
	e := editor{slot: 1, device: "offline"}
	hid.Enumerate(vendorIDS1144, productIDS1144, func(*hid.DeviceInfo) error { e.device = "connected"; return nil })
	last, _ := os.ReadFile(filepath.Join(root, "last"))
	if len(a) > 0 {
		last = []byte(a[0])
	}
	p, err := load(string(last))
	if err != nil {
		if len(a) > 0 {
			return err
		}
		p = Profile{Name: "Untitled"}
		e.unsaved = true
	} else {
		e.selectProfile(p)
	}
	_, err = tea.NewProgram(e, tea.WithAltScreen()).Run()
	return err
}
func (e *editor) save(create bool) error {
	if err := e.p.save(path(e.p.Name), create); err != nil {
		return err
	}
	e.status = "Saved"
	e.selectProfile(e.p)
	return nil
}
func (e *editor) accept() error {
	switch e.mode {
	case "Text":
		m := e.p.get(e.slot)
		m.Text = e.input
		m.Animation = ""
		if m.Text != "" {
			if _, err := m.build(); err != nil {
				return err
			}
		}
		e.p.put(m)
		e.dirty = true
		e.t = 0
	case "Load":
		p, err := load(e.list[e.index])
		if err != nil {
			return err
		}
		e.selectProfile(p)
	case "New", "Duplicate", "Rename":
		p := e.p
		old := p.Name
		if e.mode == "New" {
			p = Profile{}
		}
		p.Name = e.input
		if err := p.save(path(p.Name), true); err != nil {
			return err
		}
		e.selectProfile(p)
		if e.mode == "Rename" && valid(old) {
			return os.Remove(path(old))
		}
	case "Delete":
		if err := os.Remove(path(e.p.Name)); err != nil {
			return err
		}
		e.p = Profile{Name: "Untitled"}
		e.dirty = false
		e.unsaved = true
	case "Program":
		if err := send(e.p); err != nil {
			return err
		}
		e.status = "Programmed"
		e.device = "connected"
	}
	return nil
}
func (e editor) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch k := msg.(type) {
	case tick:
		e.t++
		return e, pulse()
	case tea.KeyMsg:
		key := k.String()
		e.status = ""
		if key == "esc" {
			e.mode = ""
			return e, nil
		}
		if e.mode != "" {
			switch key {
			case "enter":
				if e.mode == "Quit" {
					return e, tea.Quit
				}
				if err := e.accept(); err != nil {
					e.status = err.Error()
				} else {
					e.mode = ""
				}
			case "up":
				e.index = max(0, e.index-1)
			case "down":
				e.index = min(len(e.list)-1, e.index+1)
			case "backspace":
				r := []rune(e.input)
				if len(r) > 0 {
					e.input = string(r[:len(r)-1])
				}
			case "ctrl+u":
				e.input = ""
			default:
				if k.Type == tea.KeySpace {
					e.input += " "
				} else if k.Type == tea.KeyRunes {
					e.input += strings.Map(func(r rune) rune {
						if r < 32 || r == 127 {
							return -1
						}
						return r
					}, string(k.Runes))
				}
			}
			return e, nil
		}
		e.status = ""
		e.input = ""
		m := e.p.get(e.slot)
		b, _ := m.build()
		switch key {
		case "q", "ctrl+c":
			if !e.dirty {
				return e, tea.Quit
			}
			e.mode = "Quit"
		case "n", "l", "r", "x":
			if e.dirty {
				e.status = "Save or duplicate changes first"
				break
			}
			switch key {
			case "n":
				e.mode = "New"
			case "l":
				e.list = names()
				e.index = 0
				if len(e.list) > 0 {
					e.mode = "Load"
				} else {
					e.status = "No saved profiles"
				}
			case "r", "x":
				if !e.unsaved {
					if key == "r" {
						e.mode = "Rename"
					} else {
						e.mode = "Delete"
					}
				}
			}
		case "d":
			e.mode = "Duplicate"
		case "s":
			if e.unsaved {
				e.mode = "Duplicate"
			} else if err := e.save(false); err != nil {
				e.status = err.Error()
			}
		case "p":
			e.mode = "Program"
		case "?":
			e.mode = "Help"
		case "up":
			e.slot = max(1, e.slot-1)
			e.t = 0
		case "down":
			e.slot = min(8, e.slot+1)
			e.t = 0
		case "e", "enter":
			e.mode = "Text"
			e.input = m.Text
		case "[":
			if e.p.Brightness > 0 {
				e.p.Brightness--
				e.dirty = true
			}
		case "]":
			if e.p.Brightness < 255 {
				e.p.Brightness++
				e.dirty = true
			}
		case "J", "K":
			i := e.slot + 1
			if key == "K" {
				i = e.slot - 1
			}
			if i >= 1 && i <= 8 {
				other := e.p.get(i)
				other.Slot = e.slot
				m.Slot = i
				e.p.put(other)
				e.p.put(m)
				e.slot = i
				e.dirty = true
			}
		case "a", "b", "f", "left", "right", "+", "-", "delete":
			if m.Text == "" && m.Animation == "" && key != "a" {
				break
			}
			switch key {
			case "delete":
				m = Message{Slot: e.slot}
			case "a":
				anim := "rocket"
				if m.Animation == "rocket" {
					anim = "explosion"
				}
				m = Message{Slot: e.slot, Animation: anim}
			case "b":
				m.Blink = !m.Blink
			case "f":
				m.Border = !m.Border
			case "left", "right":
				delta := 1
				if key == "left" {
					delta = -1
				}
				m.Effect = effects[(int(b.Effect)+delta+len(effects))%len(effects)]
			case "+":
				m.Speed = min(8, int(b.Speed)+1)
			case "-":
				m.Speed = max(1, int(b.Speed)-1)
			}
			e.p.put(m)
			e.dirty = true
			e.t = 0
		}
	}
	return e, nil
}

var accent = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("42"))

func (e editor) View() string {
	name := e.p.Name
	if e.dirty {
		name += " *"
	}
	head := accent.Render("S1144  /  "+name) + fmt.Sprintf("    %s    brightness %d\n", e.device, e.p.Brightness)
	var rows string
	for i := 1; i <= 8; i++ {
		m := e.p.get(i)
		label := m.Text
		if m.Animation != "" {
			label = "@" + m.Animation
		}
		if label == "" {
			label = "—"
		}
		line := fmt.Sprintf("%d  %.20s", i, label)
		if i == e.slot {
			line = accent.Render("› " + line)
		}
		rows += line + "\n"
	}
	m := e.p.get(e.slot)
	if e.mode == "Text" {
		m.Text = e.input
		m.Animation = ""
	}
	b, err := m.build()
	panel := lipgloss.JoinHorizontal(lipgloss.Top, lipgloss.NewStyle().Width(26).Render(rows), accent.Render(render(b, e.t)))
	detail := fmt.Sprintf("%s   speed %d   blink %t   border %t", effects[b.Effect], b.Speed, b.Blink, b.Frame)
	if err != nil {
		detail = err.Error()
	}
	hint := "↑↓ slot   e text   ←→ effect   +/- speed   s save   p program   ? help   q quit"
	switch e.mode {
	case "Help":
		hint = "n new   l load   d duplicate   r rename   x delete   [ ] brightness\na animation   b blink   f border   J/K move   delete clear   Ctrl+U erase input   Esc back"
	case "Load":
		hint = "↑↓ select   Enter load   Esc cancel\n" + strings.Join(e.list[max(0, e.index-2):e.index], "  ") + "  " + accent.Render(e.list[e.index]) + "  " + strings.Join(e.list[e.index+1:min(len(e.list), e.index+3)], "  ")
	case "Delete", "Program", "Quit":
		hint = e.mode + "? Enter confirms, Esc cancels"
	case "Text", "Rename", "New", "Duplicate":
		hint = e.mode + " › " + e.input + "▏   Enter accept   Esc cancel"
	}
	return head + panel + "\n" + detail + "\n\n" + hint + "\n" + e.status + "\n"
}
