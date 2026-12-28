package main

import (
	"fmt"
	"github.com/spf13/cobra"
	"github.com/sstallion/go-hid"
	"io"
	"os"
	"path/filepath"
)

func main() {
	dir, e := os.UserConfigDir()
	if e == nil {
		root = filepath.Join(dir, "go-namebadge")
		e = os.MkdirAll(filepath.Join(root, "profiles"), 0700)
	}
	if e == nil {
		e = commands().Execute()
	}
	if e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
func transmit(w io.Writer, data []byte) error {
	n, e := w.Write(data)
	if e == nil && n != len(data) {
		return io.ErrShortWrite
	}
	return e
}
func send(p Profile) error {
	b, e := p.compile()
	if e != nil {
		return e
	}
	if len(p.Messages) == 0 {
		return fmt.Errorf("no messages")
	}
	data, e := b.packet()
	if e != nil {
		return e
	}
	d, e := hid.OpenFirst(vendorIDS1144, productIDS1144)
	if e != nil {
		return fmt.Errorf("open S1144: %w", e)
	}
	defer d.Close()
	if e = transmit(d, data); e != nil {
		return e
	}
	if e = p.save(filepath.Join(root, "last-sent.yaml"), false); e != nil {
		return fmt.Errorf("sent, but local history failed: %w", e)
	}
	return nil
}
func add(parent *cobra.Command, use, desc string, args cobra.PositionalArgs, run func([]string) error) *cobra.Command {
	c := &cobra.Command{Use: use, Short: desc, Args: args, RunE: func(_ *cobra.Command, a []string) error { return run(a) }}
	parent.AddCommand(c)
	return c
}
func commands() *cobra.Command {
	r := &cobra.Command{Use: "go-namebadge", Short: "Edit and program S1144 profiles", SilenceErrors: true, SilenceUsage: true, Args: cobra.NoArgs, RunE: func(_ *cobra.Command, a []string) error { return edit(a) }}
	one := cobra.ExactArgs(1)
	add(r, "edit [name]", "Open editor", cobra.MaximumNArgs(1), edit)
	add(r, "preview NAME", "Print each slot offline", one, func(a []string) error {
		p, e := load(a[0])
		if e != nil {
			return e
		}
		for _, m := range p.Messages {
			b, _ := m.build()
			fmt.Println(m.Slot, effects[b.Effect])
			fmt.Print(render(b, 0))
		}
		return nil
	})
	g := &cobra.Command{Use: "profile", Short: "Manage YAML profiles"}
	r.AddCommand(g)
	add(g, "list", "List profiles", cobra.NoArgs, func([]string) error {
		for _, s := range names() {
			fmt.Println(s)
		}
		return nil
	})
	add(g, "new NAME", "Create blank profile", one, func(a []string) error { return Profile{Name: a[0]}.save(path(a[0]), true) })
	add(g, "import FILE", "Import YAML", one, func(a []string) error {
		p, e := read(a[0])
		if e != nil {
			return e
		}
		return p.save(path(p.Name), true)
	})
	add(g, "export NAME FILE", "Export YAML", cobra.ExactArgs(2), func(a []string) error {
		p, e := load(a[0])
		if e != nil {
			return e
		}
		return p.save(a[1], true)
	})
	var m Message
	var brightness uint8
	var set *cobra.Command
	set = add(g, "set NAME", "Update a slot", one, func(a []string) error {
		p, e := load(a[0])
		if e != nil {
			return e
		}
		changed := set.Flags().Changed
		if changed("brightness") {
			p.Brightness = int(brightness)
		}
		if m.Slot == 0 && changed("brightness") && set.Flags().NFlag() == 1 {
			return p.save(path(p.Name), false)
		}
		if m.Slot < 1 || m.Slot > 8 {
			return fmt.Errorf("specify --slot 1–8")
		}
		x := p.get(m.Slot)
		if changed("text") || changed("animation") {
			x.Text = m.Text
			x.Animation = m.Animation
		}
		if changed("speed") {
			if m.Speed == 0 {
				return fmt.Errorf("speed must be 1–8")
			}
			x.Speed = m.Speed
		}
		if changed("effect") {
			x.Effect = m.Effect
		}
		if changed("blink") {
			x.Blink = m.Blink
		}
		if changed("border") {
			x.Border = m.Border
		}
		if x.Text == "" && x.Animation == "" && !changed("text") {
			return fmt.Errorf("provide --text or --animation")
		}
		p.put(x)
		return p.save(path(p.Name), false)
	})
	f := set.Flags()
	f.IntVar(&m.Slot, "slot", 0, "message 1–8")
	f.StringVar(&m.Text, "text", "", "text (empty clears slot)")
	f.StringVar(&m.Animation, "animation", "", "rocket or explosion")
	f.StringVar(&m.Effect, "effect", "", "effect name")
	f.IntVar(&m.Speed, "speed", 0, "speed 1–8")
	f.BoolVar(&m.Blink, "blink", false, "blink")
	f.BoolVar(&m.Border, "border", false, "border")
	f.Uint8Var(&brightness, "brightness", 0, "raw brightness byte")
	var file, text string
	s := add(r, "send [name]", "Program all slots", cobra.MaximumNArgs(1), func(a []string) error {
		var p Profile
		var e error
		switch {
		case len(a) == 1 && file == "" && text == "":
			p, e = load(a[0])
		case len(a) == 0 && file != "" && text == "":
			p, e = read(file)
		case len(a) == 0 && text != "" && file == "":
			p = Profile{Name: "quick", Messages: []Message{{Slot: 1, Text: text}}}
		default:
			return fmt.Errorf("choose a name, --file or --text")
		}
		if e != nil {
			return e
		}
		return send(p)
	})
	s.Flags().StringVar(&file, "file", "", "YAML path")
	s.Flags().StringVar(&text, "text", "", "quick message")
	d := &cobra.Command{Use: "device", Short: "Inspect badge"}
	r.AddCommand(d)
	add(d, "info", "Read HID descriptor", cobra.NoArgs, func([]string) error {
		dev, e := hid.OpenFirst(vendorIDS1144, productIDS1144)
		if e != nil {
			return e
		}
		defer dev.Close()
		buf := make([]byte, 4096)
		n, e := dev.GetReportDescriptor(buf)
		if e != nil {
			return e
		}
		fmt.Printf("S1144 0416:5020 HID descriptor: % x\n", buf[:n])
		return nil
	})
	rd := add(d, "read", "Check readback support", cobra.NoArgs, func([]string) error {
		return fmt.Errorf("S1144 readback unavailable: no verified read command. Local send history only: %s", filepath.Join(root, "last-sent.yaml"))
	})
	rd.Flags().String("save", "", "reserved for hardware readback")
	return r
}
