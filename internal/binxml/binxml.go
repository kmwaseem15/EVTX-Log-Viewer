// Copyright 2026 Khan Waseem
// SPDX-License-Identifier: Apache-2.0

// Package binxml is a self-contained, dependency-free reader for Windows
// EVTX files (the "ElfFile" format used by Windows Vista and later).
//
// It decodes the chunked file structure and the Binary XML (BinXML)
// token stream, including chunk-local string tables, template
// definitions and substitution arrays, and renders every record as
// event XML in the same shape that the Windows Event Log API
// (EvtRender / Get-WinEvent .ToXml()) produces.
//
// It is used as the portable fallback parser when the native Windows
// Event Log API is not available or refuses a file.
package binxml

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf16"
)

const (
	fileHeaderSize = 4096
	chunkSize      = 65536
)

var (
	fileMagic  = []byte("ElfFile\x00")
	chunkMagic = []byte("ElfChnk\x00")
	recMagic   = []byte{0x2a, 0x2a, 0x00, 0x00}
	le         = binary.LittleEndian
)

// Record is one decoded event record.
type Record struct {
	Chunk    int
	RecordID uint64
	Written  time.Time // record header timestamp (time the record was written)
	XML      string
}

// Info summarises an EVTX file header.
type Info struct {
	Size          int64
	Chunks        int  // usable chunks found on disk
	HeaderChunks  int  // chunk count claimed by the file header
	Dirty         bool // file was not closed cleanly (common for copied live logs)
	Full          bool
	NextRecordID  uint64
	MajorVersion  uint16
	MinorVersion  uint16
	EstRecords    uint64 // estimate from chunk headers
	FirstRecordID uint64
	LastRecordID  uint64
}

// Stat reads the file header and chunk headers without decoding records.
func Stat(path string) (*Info, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	hdr := make([]byte, 128)
	if _, err := f.ReadAt(hdr, 0); err != nil {
		return nil, fmt.Errorf("cannot read EVTX header: %w", err)
	}
	if string(hdr[:8]) != string(fileMagic) {
		return nil, errors.New("not an EVTX file (missing ElfFile signature)")
	}
	in := &Info{
		Size:         st.Size(),
		NextRecordID: le.Uint64(hdr[24:]),
		MinorVersion: le.Uint16(hdr[36:]),
		MajorVersion: le.Uint16(hdr[38:]),
		HeaderChunks: int(le.Uint16(hdr[42:])),
	}
	flags := le.Uint32(hdr[120:])
	in.Dirty = flags&1 != 0
	in.Full = flags&2 != 0
	n := int((st.Size() - fileHeaderSize) / chunkSize)
	ch := make([]byte, 48)
	for i := 0; i < n; i++ {
		if _, err := f.ReadAt(ch, fileHeaderSize+int64(i)*chunkSize); err != nil {
			break
		}
		if string(ch[:8]) != string(chunkMagic) {
			continue
		}
		in.Chunks++
		first, last := le.Uint64(ch[24:]), le.Uint64(ch[32:])
		if last >= first && last-first < 100000 {
			in.EstRecords += last - first + 1
		}
		if first != 0 && (in.FirstRecordID == 0 || first < in.FirstRecordID) {
			in.FirstRecordID = first
		}
		if last > in.LastRecordID {
			in.LastRecordID = last
		}
	}
	return in, nil
}

// ParseFile decodes every record in the file. Chunks are decoded in
// parallel; emit is called from multiple goroutines, so it must be safe
// for concurrent use. progress (optional) receives (chunksDone, chunksTotal).
// The returned int is the number of records that could not be decoded.
func ParseFile(path string, workers int, emit func(Record), progress func(done, total int), cancel *atomic.Bool) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return 0, err
	}
	magic := make([]byte, 8)
	if _, err := f.ReadAt(magic, 0); err != nil || string(magic) != string(fileMagic) {
		return 0, errors.New("not an EVTX file (missing ElfFile signature)")
	}
	total := int((st.Size() - fileHeaderSize) / chunkSize)
	if total <= 0 {
		return 0, nil
	}
	if workers <= 0 {
		workers = runtime.NumCPU()
	}
	if workers > total {
		workers = total
	}
	jobs := make(chan int, workers*2)
	var done int64
	var bad int64
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			buf := make([]byte, chunkSize)
			for idx := range jobs {
				if cancel != nil && cancel.Load() {
					continue
				}
				off := int64(fileHeaderSize) + int64(idx)*chunkSize
				if _, err := f.ReadAt(buf, off); err != nil && err != io.EOF {
					atomic.AddInt64(&done, 1)
					continue
				}
				c := newChunk(buf, idx)
				atomic.AddInt64(&bad, int64(c.parseRecords(emit)))
				d := atomic.AddInt64(&done, 1)
				if progress != nil {
					progress(int(d), total)
				}
			}
		}()
	}
	for i := 0; i < total; i++ {
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	return int(bad), nil
}

// ---------------------------------------------------------------------
// chunk decoding

type chunk struct {
	b     []byte
	index int
	names map[uint32]string
	tmpls map[uint32]*tmpl
}

type tmpl struct {
	nodes []*node
}

func newChunk(b []byte, index int) *chunk {
	return &chunk{b: b, index: index, names: map[uint32]string{}, tmpls: map[uint32]*tmpl{}}
}

func (c *chunk) parseRecords(emit func(Record)) (bad int) {
	b := c.b
	if string(b[:8]) != string(chunkMagic) {
		return 0
	}
	free := int(le.Uint32(b[48:]))
	if free <= 512 || free > chunkSize {
		free = chunkSize
	}
	pos := 512
	for pos+28 <= free {
		if string(b[pos:pos+4]) != string(recMagic) {
			// resynchronise on the next record signature
			nxt := indexMagic(b, pos+1, free)
			if nxt < 0 {
				break
			}
			pos = nxt
			continue
		}
		size := int(le.Uint32(b[pos+4:]))
		if size < 28 || pos+size > chunkSize {
			bad++
			nxt := indexMagic(b, pos+4, free)
			if nxt < 0 {
				break
			}
			pos = nxt
			continue
		}
		rid := le.Uint64(b[pos+8:])
		ft := le.Uint64(b[pos+16:])
		xml, err := c.renderRecord(pos+24, pos+size-4)
		if err != nil {
			bad++
		} else {
			emit(Record{Chunk: c.index, RecordID: rid, Written: filetime(ft), XML: xml})
		}
		pos += size
	}
	return bad
}

func indexMagic(b []byte, from, to int) int {
	for i := from; i+4 <= to; i++ {
		if b[i] == 0x2a && b[i+1] == 0x2a && b[i+2] == 0 && b[i+3] == 0 {
			return i
		}
	}
	return -1
}

func (c *chunk) renderRecord(start, end int) (out string, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("corrupt record: %v", r)
		}
	}()
	var sb strings.Builder
	sb.Grow(2048)
	p := &parser{c: c, pos: start, end: end}
	if err := p.renderFragment(&sb, 0); err != nil {
		return "", err
	}
	return sb.String(), nil
}

// ---------------------------------------------------------------------
// BinXML tree

type nodeKind uint8

const (
	nElem nodeKind = iota
	nText
	nSubst
	nCharRef
	nEntity
	nCDATA
	nPI
)

type attr struct {
	name  string
	value []*node
}

type node struct {
	kind     nodeKind
	name     string
	text     string
	attrs    []attr
	children []*node
	substID  uint16
	optional bool
}

type parser struct {
	c   *chunk
	pos int
	end int
}

func (p *parser) u8() byte    { v := p.c.b[p.pos]; p.pos++; return v }
func (p *parser) u16() uint16 { v := le.Uint16(p.c.b[p.pos:]); p.pos += 2; return v }
func (p *parser) u32() uint32 { v := le.Uint32(p.c.b[p.pos:]); p.pos += 4; return v }

// name reads a name reference; an inline name structure follows when the
// reference points at the current position.
func (p *parser) name() string {
	off := p.u32()
	s := p.c.nameAt(off)
	if int(off) == p.pos {
		cnt := int(le.Uint16(p.c.b[p.pos+6:]))
		p.pos += 8 + cnt*2 + 2
	}
	return s
}

func (c *chunk) nameAt(off uint32) string {
	if s, ok := c.names[off]; ok {
		return s
	}
	o := int(off)
	if o+8 > len(c.b) {
		panic("name offset out of range")
	}
	cnt := int(le.Uint16(c.b[o+6:]))
	s := utf16le(c.b[o+8 : o+8+cnt*2])
	c.names[off] = s
	return s
}

func (p *parser) utf16str() string {
	cnt := int(p.u16())
	s := utf16le(p.c.b[p.pos : p.pos+cnt*2])
	p.pos += cnt * 2
	return s
}

// parseNodes parses content nodes until an EndElement / EOF token.
func (p *parser) parseNodes(stopAtEnd bool) ([]*node, error) {
	var out []*node
	for p.pos < p.end {
		tok := p.c.b[p.pos]
		switch tok & 0xbf {
		case 0x00: // EOF
			p.pos++
			return out, nil
		case 0x04: // EndElement
			if stopAtEnd {
				p.pos++
				return out, nil
			}
			p.pos++
		case 0x0f: // fragment header
			p.pos += 4
		case 0x01:
			n, err := p.parseElement()
			if err != nil {
				return nil, err
			}
			out = append(out, n)
		case 0x05, 0x0d, 0x0e, 0x07, 0x08, 0x09, 0x0a, 0x0b:
			n, err := p.parseContent()
			if err != nil {
				return nil, err
			}
			if n != nil {
				out = append(out, n)
			}
		default:
			return nil, fmt.Errorf("unexpected BinXML token 0x%02x at 0x%x", tok, p.pos)
		}
	}
	return out, nil
}

func (p *parser) parseContent() (*node, error) {
	tok := p.u8()
	switch tok & 0xbf {
	case 0x05: // value text
		vt := p.u8()
		switch vt {
		case 0x01:
			return &node{kind: nText, text: p.utf16str()}, nil
		case 0x02:
			cnt := int(p.u16())
			s := strings.TrimRight(string(p.c.b[p.pos:p.pos+cnt]), "\x00")
			p.pos += cnt
			return &node{kind: nText, text: s}, nil
		default:
			return nil, fmt.Errorf("unsupported inline value type 0x%02x", vt)
		}
	case 0x0d, 0x0e:
		id := p.u16()
		p.u8() // declared value type
		return &node{kind: nSubst, substID: id, optional: tok&0xbf == 0x0e}, nil
	case 0x07:
		return &node{kind: nCDATA, text: p.utf16str()}, nil
	case 0x08:
		return &node{kind: nCharRef, text: strconv.Itoa(int(p.u16()))}, nil
	case 0x09:
		return &node{kind: nEntity, text: p.name()}, nil
	case 0x0a:
		return &node{kind: nPI, name: p.name()}, nil
	case 0x0b:
		return &node{kind: nPI, text: p.utf16str()}, nil
	}
	return nil, fmt.Errorf("bad content token 0x%02x", tok)
}

func (p *parser) parseElement() (*node, error) {
	tok := p.u8()
	p.u16() // dependency identifier
	p.u32() // data size
	n := &node{kind: nElem}
	n.name = p.name()
	if tok&0x40 != 0 {
		attrSize := int(p.u32())
		attrEnd := p.pos + attrSize
		for p.pos < attrEnd {
			at := p.c.b[p.pos]
			if at&0xbf != 0x06 {
				break
			}
			p.pos++
			a := attr{name: p.name()}
			for p.pos < attrEnd {
				t := p.c.b[p.pos] & 0xbf
				if t == 0x06 || t == 0x02 || t == 0x03 {
					break
				}
				v, err := p.parseContent()
				if err != nil {
					return nil, err
				}
				a.value = append(a.value, v)
			}
			n.attrs = append(n.attrs, a)
		}
		p.pos = attrEnd
	}
	switch p.c.b[p.pos] {
	case 0x03: // CloseEmptyElement
		p.pos++
		return n, nil
	case 0x02: // CloseStartElement
		p.pos++
		kids, err := p.parseNodes(true)
		if err != nil {
			return nil, err
		}
		n.children = kids
		return n, nil
	}
	return nil, fmt.Errorf("expected close token at 0x%x, got 0x%02x", p.pos, p.c.b[p.pos])
}

// ---------------------------------------------------------------------
// template instances & rendering

type value struct {
	typ  byte
	data []byte
	off  int // chunk offset of data (needed for nested BinXML)
}

func (p *parser) template(defOff uint32) (*tmpl, error) {
	if t, ok := p.c.tmpls[defOff]; ok {
		return t, nil
	}
	o := int(defOff)
	if o+24 > len(p.c.b) {
		return nil, errors.New("template offset out of range")
	}
	size := int(le.Uint32(p.c.b[o+20:]))
	sub := &parser{c: p.c, pos: o + 24, end: o + 24 + size}
	if sub.end > len(p.c.b) {
		return nil, errors.New("template size out of range")
	}
	nodes, err := sub.parseNodes(false)
	if err != nil {
		return nil, err
	}
	t := &tmpl{nodes: nodes}
	p.c.tmpls[defOff] = t
	return t, nil
}

// renderFragment renders a BinXML fragment starting at p.pos.
func (p *parser) renderFragment(sb *strings.Builder, depth int) error {
	if depth > 8 {
		return errors.New("BinXML nesting too deep")
	}
	for p.pos < p.end {
		tok := p.c.b[p.pos]
		switch tok & 0xbf {
		case 0x0f:
			p.pos += 4
		case 0x00:
			p.pos++
			return nil
		case 0x0c: // TemplateInstance
			p.pos++
			p.u8()
			p.u32() // template id
			defOff := p.u32()
			if int(defOff) == p.pos {
				size := int(le.Uint32(p.c.b[p.pos+20:]))
				p.pos += 24 + size
			}
			t, err := p.template(defOff)
			if err != nil {
				return err
			}
			cnt := int(p.u32())
			if cnt > 4096 {
				return errors.New("implausible substitution count")
			}
			type desc struct {
				size int
				typ  byte
			}
			ds := make([]desc, cnt)
			for i := range ds {
				ds[i].size = int(p.u16())
				ds[i].typ = p.u8()
				p.u8()
			}
			vals := make([]value, cnt)
			for i, d := range ds {
				if p.pos+d.size > len(p.c.b) {
					return errors.New("substitution value out of range")
				}
				vals[i] = value{typ: d.typ, data: p.c.b[p.pos : p.pos+d.size], off: p.pos}
				p.pos += d.size
			}
			r := renderer{c: p.c, vals: vals, depth: depth}
			for _, n := range t.nodes {
				r.node(sb, n)
			}
		case 0x01:
			n, err := p.parseElement()
			if err != nil {
				return err
			}
			r := renderer{c: p.c, depth: depth}
			r.node(sb, n)
		default:
			n, err := p.parseContent()
			if err != nil {
				return err
			}
			r := renderer{c: p.c, depth: depth}
			r.node(sb, n)
		}
	}
	return nil
}

type renderer struct {
	c     *chunk
	vals  []value
	depth int
}

func (r *renderer) subst(n *node) (string, bool) {
	if int(n.substID) >= len(r.vals) {
		return "", false
	}
	v := r.vals[n.substID]
	if v.typ == 0x00 || (len(v.data) == 0 && v.typ != 0x01) {
		return "", false
	}
	if v.typ == 0x21 { // nested BinXML
		var sb strings.Builder
		p := &parser{c: r.c, pos: v.off, end: v.off + len(v.data)}
		if err := p.renderFragment(&sb, r.depth+1); err != nil {
			return "", false
		}
		return sb.String(), true
	}
	return escText(formatValue(v.typ, v.data)), true
}

func (r *renderer) node(sb *strings.Builder, n *node) {
	switch n.kind {
	case nText:
		sb.WriteString(escText(n.text))
	case nCDATA:
		sb.WriteString("<![CDATA[" + n.text + "]]>")
	case nCharRef:
		sb.WriteString("&#" + n.text + ";")
	case nEntity:
		sb.WriteString("&" + n.text + ";")
	case nPI:
		// processing instructions are not meaningful in event XML
	case nSubst:
		if s, ok := r.subst(n); ok {
			sb.WriteString(s)
		}
	case nElem:
		sb.WriteByte('<')
		sb.WriteString(n.name)
		for _, a := range n.attrs {
			var v strings.Builder
			present := false
			for _, an := range a.value {
				switch an.kind {
				case nSubst:
					if s, ok := r.subst(an); ok {
						v.WriteString(s)
						present = true
					} else if !an.optional {
						present = true
					}
				case nText:
					v.WriteString(escText(an.text))
					present = true
				case nCharRef:
					v.WriteString("&#" + an.text + ";")
					present = true
				case nEntity:
					v.WriteString("&" + an.text + ";")
					present = true
				}
			}
			if !present {
				continue
			}
			sb.WriteByte(' ')
			sb.WriteString(a.name)
			sb.WriteString("='")
			sb.WriteString(strings.ReplaceAll(v.String(), "'", "&apos;"))
			sb.WriteByte('\'')
		}
		if len(n.children) == 0 {
			sb.WriteString("/>")
			return
		}
		sb.WriteByte('>')
		for _, ch := range n.children {
			r.node(sb, ch)
		}
		sb.WriteString("</")
		sb.WriteString(n.name)
		sb.WriteByte('>')
	}
}

// ---------------------------------------------------------------------
// value formatting (matches EvtRender conventions)

func formatValue(t byte, d []byte) string {
	if t&0x80 != 0 {
		return formatArray(t&0x7f, d)
	}
	switch t {
	case 0x01:
		return strings.TrimRight(utf16le(d), "\x00")
	case 0x02:
		return strings.TrimRight(string(d), "\x00")
	case 0x03:
		return strconv.Itoa(int(int8(d[0])))
	case 0x04:
		return strconv.Itoa(int(d[0]))
	case 0x05:
		return strconv.Itoa(int(int16(le.Uint16(d))))
	case 0x06:
		return strconv.Itoa(int(le.Uint16(d)))
	case 0x07:
		return strconv.FormatInt(int64(int32(le.Uint32(d))), 10)
	case 0x08:
		return strconv.FormatUint(uint64(le.Uint32(d)), 10)
	case 0x09:
		return strconv.FormatInt(int64(le.Uint64(d)), 10)
	case 0x0a:
		return strconv.FormatUint(le.Uint64(d), 10)
	case 0x0b:
		return strconv.FormatFloat(float64(math.Float32frombits(le.Uint32(d))), 'g', -1, 32)
	case 0x0c:
		return strconv.FormatFloat(math.Float64frombits(le.Uint64(d)), 'g', -1, 64)
	case 0x0d:
		if le.Uint32(d) != 0 {
			return "true"
		}
		return "false"
	case 0x0e:
		return strings.ToUpper(hex.EncodeToString(d))
	case 0x0f:
		if len(d) < 16 {
			return ""
		}
		return fmt.Sprintf("{%08X-%04X-%04X-%04X-%012X}", le.Uint32(d), le.Uint16(d[4:]), le.Uint16(d[6:]),
			binary.BigEndian.Uint16(d[8:]), d[10:16])
	case 0x10:
		if len(d) == 8 {
			return fmt.Sprintf("0x%016x", le.Uint64(d))
		}
		return fmt.Sprintf("0x%08x", le.Uint32(d))
	case 0x11:
		return FormatTime(filetime(le.Uint64(d)))
	case 0x12:
		if len(d) < 16 {
			return ""
		}
		tm := time.Date(int(le.Uint16(d)), time.Month(le.Uint16(d[2:])), int(le.Uint16(d[6:])),
			int(le.Uint16(d[8:])), int(le.Uint16(d[10:])), int(le.Uint16(d[12:])),
			int(le.Uint16(d[14:]))*1e6, time.UTC)
		return FormatTime(tm)
	case 0x13:
		return formatSID(d)
	case 0x14:
		return fmt.Sprintf("0x%x", le.Uint32(d))
	case 0x15:
		return fmt.Sprintf("0x%x", le.Uint64(d))
	}
	return strings.ToUpper(hex.EncodeToString(d))
}

func formatArray(t byte, d []byte) string {
	var parts []string
	switch t {
	case 0x01:
		for _, s := range strings.Split(utf16le(d), "\x00") {
			if s != "" {
				parts = append(parts, s)
			}
		}
	case 0x02:
		for _, s := range strings.Split(string(d), "\x00") {
			if s != "" {
				parts = append(parts, s)
			}
		}
	default:
		sz := map[byte]int{0x03: 1, 0x04: 1, 0x05: 2, 0x06: 2, 0x07: 4, 0x08: 4, 0x09: 8, 0x0a: 8,
			0x0b: 4, 0x0c: 8, 0x0d: 4, 0x0f: 16, 0x11: 8, 0x12: 16, 0x14: 4, 0x15: 8}[t]
		if sz == 0 {
			return strings.ToUpper(hex.EncodeToString(d))
		}
		for i := 0; i+sz <= len(d); i += sz {
			parts = append(parts, formatValue(t, d[i:i+sz]))
		}
	}
	return strings.Join(parts, ", ")
}

func formatSID(d []byte) string {
	if len(d) < 8 {
		return ""
	}
	n := int(d[1])
	var auth uint64
	for i := 2; i < 8; i++ {
		auth = auth<<8 | uint64(d[i])
	}
	var sb strings.Builder
	sb.WriteString("S-" + strconv.Itoa(int(d[0])) + "-" + strconv.FormatUint(auth, 10))
	for i := 0; i < n && 8+i*4+4 <= len(d); i++ {
		sb.WriteString("-" + strconv.FormatUint(uint64(le.Uint32(d[8+i*4:])), 10))
	}
	return sb.String()
}

func filetime(ft uint64) time.Time {
	if ft == 0 {
		return time.Date(1601, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	// 100ns intervals since 1601-01-01
	const epochDiff = 116444736000000000
	if ft < epochDiff {
		return time.Unix(0, 0).UTC().Add(-time.Duration((epochDiff-ft)/10000) * time.Millisecond)
	}
	ns := int64(ft-epochDiff) * 100
	return time.Unix(0, ns).UTC()
}

// FormatTime renders a timestamp the way EvtRender does (7 fractional digits).
func FormatTime(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.0000000Z")
}

func utf16le(b []byte) string {
	n := len(b) / 2
	if n == 0 {
		return ""
	}
	// fast path for ASCII
	ascii := true
	for i := 0; i < n; i++ {
		if b[2*i+1] != 0 || b[2*i] >= 0x80 {
			ascii = false
			break
		}
	}
	if ascii {
		out := make([]byte, n)
		for i := 0; i < n; i++ {
			out[i] = b[2*i]
		}
		return string(out)
	}
	u := make([]uint16, n)
	for i := range u {
		u[i] = le.Uint16(b[2*i:])
	}
	return string(utf16.Decode(u))
}

var textEsc = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

func escText(s string) string {
	s = stripInvalid(s)
	if !strings.ContainsAny(s, "&<>") {
		return s
	}
	return textEsc.Replace(s)
}

// stripInvalid removes characters that are not legal in XML 1.0 text.
func stripInvalid(s string) string {
	ok := true
	for _, r := range s {
		if (r < 0x20 && r != '\t' && r != '\n' && r != '\r') || r == 0xFFFE || r == 0xFFFF {
			ok = false
			break
		}
	}
	if ok {
		return s
	}
	return strings.Map(func(r rune) rune {
		if (r < 0x20 && r != '\t' && r != '\n' && r != '\r') || r == 0xFFFE || r == 0xFFFF {
			return -1
		}
		return r
	}, s)
}
