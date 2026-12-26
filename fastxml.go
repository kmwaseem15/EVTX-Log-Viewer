// Copyright 2026 Khan Waseem
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"
)

// interner de-duplicates the highly repetitive strings of an event log
// (provider, computer, channel, field names…) to keep memory flat.
type interner struct {
	mu sync.Mutex
	m  map[string]string
}

func newInterner() *interner { return &interner{m: make(map[string]string, 1024)} }

func (in *interner) get(s string) string {
	if in == nil || s == "" || len(s) > 200 {
		return s
	}
	in.mu.Lock()
	v, ok := in.m[s]
	if !ok {
		v = strings.Clone(s)
		in.m[v] = v
	}
	in.mu.Unlock()
	return v
}

type xframe struct {
	name     string
	hasChild bool
	text     strings.Builder
	dataName string
	hasName  bool
}

// evParser is a small, allocation-light parser for the event XML produced by
// EvtRender and by the built-in BinXML renderer. It understands exactly what
// that XML contains (elements, attributes, text, CDATA, standard entities),
// which makes it many times faster than encoding/xml.
type evParser struct {
	e       *Event
	in      *interner
	stack   []*xframe
	section string
	dataIdx int
}

func decodeEventXML(raw string, e *Event, in *interner) error {
	p := &evParser{e: e, in: in}
	return p.parse(raw)
}

func (p *evParser) push(name string) *xframe {
	if n := len(p.stack); n > 0 {
		p.stack[n-1].hasChild = true
	}
	f := &xframe{name: name}
	p.stack = append(p.stack, f)
	if len(p.stack) == 2 {
		p.section = name
	}
	return f
}

func (p *evParser) pop() error {
	n := len(p.stack)
	if n == 0 {
		return errors.New("unbalanced end tag")
	}
	f := p.stack[n-1]
	p.closeElem(f, n)
	p.stack = p.stack[:n-1]
	if n == 2 {
		p.section = ""
	}
	return nil
}

func (p *evParser) parse(s string) error {
	sawEvent := false
	i := 0
	for i < len(s) {
		lt := strings.IndexByte(s[i:], '<')
		if lt < 0 {
			break
		}
		if lt > 0 && len(p.stack) > 0 {
			appendText(&p.stack[len(p.stack)-1].text, s[i:i+lt])
		}
		i += lt
		rest := s[i:]
		if len(rest) < 2 {
			return errors.New("truncated XML")
		}
		switch rest[1] {
		case '?':
			j := strings.Index(rest, "?>")
			if j < 0 {
				return errors.New("unterminated processing instruction")
			}
			i += j + 2
			continue
		case '!':
			if strings.HasPrefix(rest, "<![CDATA[") {
				j := strings.Index(rest, "]]>")
				if j < 0 {
					return errors.New("unterminated CDATA")
				}
				if len(p.stack) > 0 {
					p.stack[len(p.stack)-1].text.WriteString(rest[9:j])
				}
				i += j + 3
				continue
			}
			j := strings.Index(rest, "-->")
			if j < 0 {
				j = strings.IndexByte(rest, '>')
				if j < 0 {
					return errors.New("unterminated declaration")
				}
				i += j + 1
				continue
			}
			i += j + 3
			continue
		case '/':
			j := strings.IndexByte(rest, '>')
			if j < 0 {
				return errors.New("unterminated end tag")
			}
			i += j + 1
			if err := p.pop(); err != nil {
				return err
			}
			continue
		}
		// start tag
		j := 1
		for j < len(rest) && !isSpace(rest[j]) && rest[j] != '>' && rest[j] != '/' {
			j++
		}
		name := localName(rest[1:j])
		f := p.push(name)
		depth := len(p.stack)
		if depth == 1 {
			if name != "Event" {
				return errors.New("root element is not <Event>")
			}
			sawEvent = true
		}
		closed := false
		for !closed {
			for j < len(rest) && isSpace(rest[j]) {
				j++
			}
			if j >= len(rest) {
				return errors.New("unterminated start tag")
			}
			if rest[j] == '>' {
				j++
				break
			}
			if rest[j] == '/' {
				j++
				for j < len(rest) && rest[j] != '>' {
					j++
				}
				j++
				if err := p.pop(); err != nil {
					return err
				}
				closed = true
				break
			}
			k := j
			for k < len(rest) && rest[k] != '=' && !isSpace(rest[k]) && rest[k] != '>' {
				k++
			}
			an := localName(rest[j:k])
			for k < len(rest) && (isSpace(rest[k]) || rest[k] == '=') {
				k++
			}
			if k >= len(rest) {
				return errors.New("bad attribute")
			}
			q := rest[k]
			if q != '\'' && q != '"' {
				return errors.New("unquoted attribute")
			}
			end := strings.IndexByte(rest[k+1:], q)
			if end < 0 {
				return errors.New("unterminated attribute")
			}
			av := unescape(rest[k+1 : k+1+end])
			j = k + 1 + end + 1
			p.attr(f, depth, an, av)
		}
		i += j
	}
	if !sawEvent {
		return errors.New("no <Event> element")
	}
	if d := p.e.Data; cap(d) > len(d) {
		p.e.Data = append(make([]KV, 0, len(d)), d...)
	}
	return nil
}

func (p *evParser) attr(f *xframe, depth int, an, av string) {
	e, in := p.e, p.in
	if p.section == "System" && depth == 3 {
		switch f.name {
		case "Provider":
			if an == "Name" {
				e.Provider = in.get(av)
			} else if an == "EventSourceName" && e.Provider == "" {
				e.Provider = in.get(av)
			}
		case "TimeCreated":
			if an == "SystemTime" {
				if t, err := time.Parse(time.RFC3339Nano, av); err == nil {
					e.TimeNs = t.UnixNano()
				}
			}
		case "Correlation":
			if an == "ActivityID" {
				e.Activity = in.get(av)
			}
		case "Execution":
			if an == "ProcessID" {
				e.ProcessID = in.get(av)
			} else if an == "ThreadID" {
				e.ThreadID = in.get(av)
			}
		case "Security":
			if an == "UserID" {
				e.UserID = in.get(av)
			}
		}
		return
	}
	if p.section == "EventData" && depth == 3 && f.name == "Data" && an == "Name" {
		f.dataName = av
		f.hasName = true
	}
}

func (p *evParser) closeElem(f *xframe, depth int) {
	e, in := p.e, p.in
	switch p.section {
	case "System":
		if depth != 3 {
			return
		}
		t := strings.TrimSpace(f.text.String())
		switch f.name {
		case "EventID":
			if v, err := strconv.ParseUint(t, 10, 32); err == nil {
				e.EventID = uint32(v)
			}
		case "Version":
			e.Version = in.get(t)
		case "Level":
			if v, err := strconv.ParseUint(t, 10, 8); err == nil {
				e.Level = uint8(v)
			}
		case "Task":
			e.Task = in.get(t)
		case "Opcode":
			e.Opcode = in.get(t)
		case "Keywords":
			e.Keywords = in.get(t)
			if kw, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(t), "0x"), 16, 64); err == nil {
				if kw&0x0020000000000000 != 0 {
					e.Audit = 1
				} else if kw&0x0010000000000000 != 0 {
					e.Audit = 2
				}
			}
		case "EventRecordID":
			if v, err := strconv.ParseUint(t, 10, 64); err == nil {
				e.RecordID = v
			}
		case "Channel":
			e.Channel = in.get(t)
		case "Computer":
			e.Computer = in.get(t)
		}
	case "EventData":
		if depth != 3 {
			return
		}
		p.dataIdx++
		switch f.name {
		case "Data":
			k := f.dataName
			if !f.hasName || k == "" {
				k = "Data[" + strconv.Itoa(p.dataIdx) + "]"
			}
			e.Data = append(e.Data, KV{K: in.get(k), V: strings.Clone(f.text.String())})
		case "Binary":
			if v := strings.TrimSpace(f.text.String()); v != "" {
				e.Data = append(e.Data, KV{K: "Binary", V: strings.Clone(v)})
			}
		default:
			e.Data = append(e.Data, KV{K: in.get(f.name), V: strings.Clone(f.text.String())})
		}
	case "UserData":
		// leaves below the provider-specific wrapper element
		if depth >= 4 && !f.hasChild {
			name := f.name
			if depth > 4 {
				parts := make([]string, 0, depth-3)
				for _, fr := range p.stack[3 : depth-1] {
					parts = append(parts, fr.name)
				}
				name = strings.Join(append(parts, f.name), ".")
			}
			e.Data = append(e.Data, KV{K: in.get(name), V: strings.Clone(strings.TrimSpace(f.text.String()))})
		}
	case "RenderingInfo":
		if depth == 3 && f.name == "Message" && e.Message == "" {
			e.Message = strings.Clone(f.text.String())
		}
	}
}

func isSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

func localName(n string) string {
	if i := strings.IndexByte(n, ':'); i >= 0 {
		return n[i+1:]
	}
	return n
}

func appendText(b *strings.Builder, s string) {
	if strings.IndexByte(s, '&') < 0 {
		b.WriteString(s)
		return
	}
	b.WriteString(unescape(s))
}

func unescape(s string) string {
	if strings.IndexByte(s, '&') < 0 {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '&' {
			b.WriteByte(c)
			continue
		}
		j := strings.IndexByte(s[i:], ';')
		if j < 0 || j > 12 {
			b.WriteByte(c)
			continue
		}
		ent := s[i+1 : i+j]
		switch ent {
		case "lt":
			b.WriteByte('<')
		case "gt":
			b.WriteByte('>')
		case "amp":
			b.WriteByte('&')
		case "quot":
			b.WriteByte('"')
		case "apos":
			b.WriteByte('\'')
		default:
			if len(ent) > 1 && ent[0] == '#' {
				var v uint64
				var err error
				if ent[1] == 'x' || ent[1] == 'X' {
					v, err = strconv.ParseUint(ent[2:], 16, 32)
				} else {
					v, err = strconv.ParseUint(ent[1:], 10, 32)
				}
				if err == nil {
					b.WriteRune(rune(v))
					break
				}
			}
			b.WriteString(s[i : i+j+1])
		}
		i += j
	}
	return b.String()
}
