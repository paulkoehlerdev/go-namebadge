package main

import (
	"bytes"
	"fmt"
)

type badgeEffect uint8

const (
	Left badgeEffect = iota
	Right
	Up
	Down
	Freeze
	Animation
	Snow
	Volume
	Laser
)

type badgeMessage struct {
	Blink  bool
	Frame  bool
	Speed  uint8
	Effect badgeEffect
	Canvas canvas
}

type Badge struct {
	Brightness uint8
	Messages   [nMaxMsges]badgeMessage
}

func (b *Badge) setMessage(i uint8, message badgeMessage) {
	b.Messages[i] = message
}

func (b *Badge) generateHeader() badgeHeader {
	header := defaultHeader()
	header.Brightness = b.Brightness

	for i, message := range b.Messages {
		if message.Canvas.len() == 0 {
			continue
		}
		header.Flash |= boolToUint8(message.Blink) << uint8(i)
		header.Border |= boolToUint8(message.Frame) << uint8(i)
		header.LineConf[i] = ((message.Speed - 1) << 4) | (uint8(message.Effect) & 0x0F)
		header.MsgLen[i] = message.Canvas.len()
	}

	return header
}

func boolToUint8(b bool) uint8 {
	if b {
		return 1
	}
	return 0
}

func (b *Badge) packet() ([]byte, error) {
	var buf bytes.Buffer
	if err := b.generateHeader().toBytes(&buf); err != nil {
		return nil, err
	}
	for _, m := range b.Messages {
		buf.Write(m.Canvas.Data)
	}
	if buf.Len() > 8192 {
		return nil, fmt.Errorf("badge capacity exceeded (8192 bytes)")
	}
	return buf.Bytes(), nil
}
