// Copyright 2026 Khan Waseem
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"encoding/xml"
	"evtxviewer/internal/binxml"
	"strconv"
	"strings"
	"time"
)

// KV is one EventData / UserData field.
type KV struct {
	K string `json:"k"`
	V string `json:"v"`
}

// Event is the normalised in-memory representation of one record.
// The raw event XML is kept out of memory (spilled to a temp file) and is
// fetched on demand for the detail view and exports.
type Event struct {
	Log       uint16
	Seq       uint32
	Level     uint8
	Audit     uint8 // 0 none, 1 success, 2 failure
	EventID   uint32
	RecordID  uint64
	TimeNs    int64 // TimeCreated, unix nanoseconds UTC
	Provider  string
	Computer  string
	Channel   string
	UserID    string
	Keywords  string
	Task      string
	Opcode    string
	Version   string
	ProcessID string
	ThreadID  string
	Activity  string
	Data      []KV
	Message   string
	xmlOff    int64
	xmlLen    int32
}

var levelNames = [...]string{"Information", "Critical", "Error", "Warning", "Information", "Verbose"}

// LevelName follows Event Viewer: 0 (LogAlways) is displayed as Information.
func LevelName(l uint8) string {
	if int(l) < len(levelNames) {
		return levelNames[l]
	}
	return "Level " + strconv.Itoa(int(l))
}

// levelBucket maps raw level to a filter bucket index:
// 1 Critical, 2 Error, 3 Warning, 4 Information, 5 Verbose
func levelBucket(l uint8) int {
	switch l {
	case 1, 2, 3, 5:
		return int(l)
	case 0, 4:
		return 4
	}
	return 5
}

func (e *Event) LevelName() string { return LevelName(e.Level) }

// TimeString renders TimeCreated exactly like EvtRender (7 fractional digits, UTC).
func (e *Event) TimeString() string {
	if e.TimeNs == 0 {
		return ""
	}
	return binxml.FormatTime(time.Unix(0, e.TimeNs))
}

func (e *Event) AuditName() string {
	switch e.Audit {
	case 1:
		return "Audit Success"
	case 2:
		return "Audit Failure"
	}
	return ""
}

// ---------------------------------------------------------------------
// XML decoding (shared by the Windows API path and the built-in parser)

type xEvent struct {
	System struct {
		Provider struct {
			Name            string `xml:"Name,attr"`
			Guid            string `xml:"Guid,attr"`
			EventSourceName string `xml:"EventSourceName,attr"`
		} `xml:"Provider"`
		EventID     string `xml:"EventID"`
		Version     string `xml:"Version"`
		Level       string `xml:"Level"`
		Task        string `xml:"Task"`
		Opcode      string `xml:"Opcode"`
		Keywords    string `xml:"Keywords"`
		TimeCreated struct {
			SystemTime string `xml:"SystemTime,attr"`
		} `xml:"TimeCreated"`
		EventRecordID string `xml:"EventRecordID"`
		Correlation   struct {
			ActivityID string `xml:"ActivityID,attr"`
		} `xml:"Correlation"`
		Execution struct {
			ProcessID string `xml:"ProcessID,attr"`
			ThreadID  string `xml:"ThreadID,attr"`
		} `xml:"Execution"`
		Channel  string `xml:"Channel"`
		Computer string `xml:"Computer"`
		Security struct {
			UserID string `xml:"UserID,attr"`
		} `xml:"Security"`
	} `xml:"System"`
	EventData *struct {
		Data []struct {
			Name  string `xml:"Name,attr"`
			Value string `xml:",chardata"`
			Inner string `xml:",innerxml"`
		} `xml:"Data"`
		Binary string `xml:"Binary"`
	} `xml:"EventData"`
	UserData *xNode `xml:"UserData"`
	// RenderingInfo is present when the XML came from EvtFormatMessageXml
	RenderingInfo *struct {
		Message string `xml:"Message"`
	} `xml:"RenderingInfo"`
}

type xNode struct {
	XMLName xml.Name
	Attrs   []xml.Attr `xml:",any,attr"`
	Text    string     `xml:",chardata"`
	Nodes   []xNode    `xml:",any"`
}

func flattenUserData(n *xNode, prefix string, out *[]KV) {
	for i := range n.Nodes {
		c := &n.Nodes[i]
		name := c.XMLName.Local
		if prefix != "" {
			name = prefix + "." + name
		}
		if len(c.Nodes) == 0 {
			*out = append(*out, KV{K: name, V: strings.TrimSpace(c.Text)})
			continue
		}
		flattenUserData(c, name, out)
	}
}

// decodeEventXMLStd is the encoding/xml reference decoder (used by tests to
// validate the fast parser).
func decodeEventXMLStd(raw string, e *Event) error {
	var x xEvent
	d := xml.NewDecoder(strings.NewReader(raw))
	d.Strict = false
	if err := d.Decode(&x); err != nil {
		return err
	}
	s := &x.System
	e.Provider = s.Provider.Name
	if e.Provider == "" {
		e.Provider = s.Provider.EventSourceName
	}
	if id, err := strconv.ParseUint(strings.TrimSpace(s.EventID), 10, 32); err == nil {
		e.EventID = uint32(id)
	}
	if lv, err := strconv.ParseUint(strings.TrimSpace(s.Level), 10, 8); err == nil {
		e.Level = uint8(lv)
	}
	e.Version = s.Version
	e.Task = s.Task
	e.Opcode = s.Opcode
	e.Keywords = s.Keywords
	if kw, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(s.Keywords), "0x"), 16, 64); err == nil {
		if kw&0x0020000000000000 != 0 {
			e.Audit = 1
		} else if kw&0x0010000000000000 != 0 {
			e.Audit = 2
		}
	}
	if s.TimeCreated.SystemTime != "" {
		if t, err := time.Parse(time.RFC3339Nano, s.TimeCreated.SystemTime); err == nil {
			e.TimeNs = t.UnixNano()
		}
	}
	if rid, err := strconv.ParseUint(strings.TrimSpace(s.EventRecordID), 10, 64); err == nil {
		e.RecordID = rid
	}
	e.Activity = s.Correlation.ActivityID
	e.ProcessID = s.Execution.ProcessID
	e.ThreadID = s.Execution.ThreadID
	e.Channel = s.Channel
	e.Computer = s.Computer
	e.UserID = s.Security.UserID
	if x.EventData != nil {
		for i, dd := range x.EventData.Data {
			k := dd.Name
			if k == "" {
				k = "Data[" + strconv.Itoa(i+1) + "]"
			}
			v := dd.Value
			if strings.Contains(dd.Inner, "<") {
				v = dd.Inner
			}
			e.Data = append(e.Data, KV{K: k, V: v})
		}
		if b := strings.TrimSpace(x.EventData.Binary); b != "" {
			e.Data = append(e.Data, KV{K: "Binary", V: b})
		}
	}
	if x.UserData != nil {
		flattenUserData(x.UserData, "", &e.Data)
	}
	if x.RenderingInfo != nil && e.Message == "" {
		e.Message = x.RenderingInfo.Message
	}
	return nil
}

// dataSummary mirrors the original viewer's "Name=Value | ..." string.
func (e *Event) dataSummary() string {
	var sb strings.Builder
	for i, kv := range e.Data {
		if i > 0 {
			sb.WriteString(" | ")
		}
		if strings.HasPrefix(kv.K, "Data[") {
			sb.WriteString(kv.V)
		} else {
			sb.WriteString(kv.K)
			sb.WriteByte('=')
			sb.WriteString(kv.V)
		}
	}
	return sb.String()
}

// dataPreview is dataSummary without the fields that say nothing in a table
// row: empty values, "-", bare GUIDs, and Sysmon's UtcTime, which repeats the
// Time column.
// Search, details and exports still use every field.
func (e *Event) dataPreview() string {
	kept := make([]KV, 0, len(e.Data))
	for _, kv := range e.Data {
		if v := strings.TrimSpace(kv.V); v == "" || v == "-" || kv.K == "UtcTime" || (len(v) == 38 && v[0] == '{' && v[37] == '}') {
			continue
		}
		kept = append(kept, kv)
	}
	if len(kept) == 0 {
		return e.dataSummary()
	}
	return (&Event{Data: kept}).dataSummary()
}

// preview is the single-line text shown in the table's Message column.
func (e *Event) preview(max int) string {
	s := e.Message
	if s == "" {
		s = e.dataPreview()
	}
	s = collapseSpace(s)
	if len(s) > max {
		cut := max
		for cut > 0 && (s[cut]&0xC0) == 0x80 {
			cut--
		}
		s = s[:cut] + "…"
	}
	return s
}

func collapseSpace(s string) string {
	var sb strings.Builder
	sb.Grow(len(s))
	sp := false
	for _, r := range s {
		if r == '\r' || r == '\n' || r == '\t' || r == ' ' {
			if !sp {
				sb.WriteByte(' ')
				sp = true
			}
			continue
		}
		sp = false
		sb.WriteRune(r)
	}
	return strings.TrimSpace(sb.String())
}
