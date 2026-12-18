package opensubsonic

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"strconv"
)

// xmlNamespace is the namespace every XML subsonic-response declares.
const xmlNamespace = "http://subsonic.org/restapi"

// Code is an error element's code, as the docs' "Error" page lists them.
type Code int

// The codes a server answers. A code is always sent inside an envelope
// whose HTTP status is 200.
const (
	CodeGeneric          Code = 0
	CodeMissingParameter Code = 10
	CodeWrongCredentials Code = 40
	CodeMechanism        Code = 42 // the authentication mechanism is not supported
	CodeConflict         Code = 43 // more than one authentication mechanism was sent
	CodeInvalidAPIKey    Code = 44
)

// ContentType is the Content-Type header of a response in f.
func (f Format) ContentType() string {
	if f == JSON {
		return "application/json; charset=utf-8"
	}
	return "application/xml; charset=utf-8"
}

// Server names the answering server in every envelope it encodes: Type
// is the server's name and Version its own version, the envelope's type
// and serverVersion. Every envelope also declares openSubsonic.
type Server struct {
	Type    string
	Version string
}

// Payload is the one element an ok envelope carries. Name is both its
// XML element and its JSON member. Value must marshal under encoding/xml
// and encoding/json alike: a slice becomes repeated elements in XML and
// an array in JSON. The zero Payload carries nothing, as ping answers.
type Payload struct {
	Name  string
	Value any
}

// License is getLicense's payload.
type License struct {
	Valid bool `json:"valid" xml:"valid,attr"`
}

// Extension is one entry of getOpenSubsonicExtensions' payload: an
// extension's name and the versions of it the server implements.
type Extension struct {
	Name     string `json:"name" xml:"name,attr"`
	Versions []int  `json:"versions" xml:"versions"`
}

// Indexes is getIndexes' payload with no index in it.
type Indexes struct {
	LastModified    int64  `json:"lastModified" xml:"lastModified,attr"`
	IgnoredArticles string `json:"ignoredArticles" xml:"ignoredArticles,attr"`
}

// Empty is the payload of an element the docs declare with every member
// optional, for a server that has nothing to put in it.
type Empty struct{}

// head is the envelope's fixed part, in the member order servers send.
type head struct {
	Status        string     `json:"status"`
	Version       string     `json:"version"`
	Type          string     `json:"type"`
	ServerVersion string     `json:"serverVersion"`
	OpenSubsonic  bool       `json:"openSubsonic"`
	Error         *wireError `json:"error,omitempty"`
}

// EncodeOK encodes an ok envelope carrying p in f.
func (s Server) EncodeOK(f Format, p Payload) ([]byte, error) {
	return s.encode(f, s.head("ok", nil), p)
}

// EncodeError encodes a failed envelope whose error element carries
// code and message, in f.
func (s Server) EncodeError(f Format, code Code, message string) ([]byte, error) {
	return s.encode(f, s.head("failed", &wireError{Code: int(code), Message: message}), Payload{})
}

func (s Server) head(status string, e *wireError) head {
	return head{Status: status, Version: apiVersion, Type: s.Type, ServerVersion: s.Version, OpenSubsonic: true, Error: e}
}

func (s Server) encode(f Format, h head, p Payload) ([]byte, error) {
	if f == JSON {
		return encodeJSON(h, p)
	}
	return encodeXML(h, p)
}

// encodeJSON writes the envelope as the one member of the top-level
// object, with the payload as the envelope's last member.
func encodeJSON(h head, p Payload) ([]byte, error) {
	fixed, err := json.Marshal(h)
	if err != nil {
		return nil, fmt.Errorf("encode envelope: %w", err)
	}
	var b bytes.Buffer
	b.WriteString(`{"subsonic-response":`)
	if p.Name == "" {
		b.Write(fixed)
		b.WriteString("}")
		return b.Bytes(), nil
	}
	value, err := json.Marshal(p.Value)
	if err != nil {
		return nil, fmt.Errorf("encode %s: %w", p.Name, err)
	}
	name, err := json.Marshal(p.Name)
	if err != nil {
		return nil, fmt.Errorf("encode payload name: %w", err)
	}
	b.Write(fixed[:len(fixed)-1])
	b.WriteString(",")
	b.Write(name)
	b.WriteString(":")
	b.Write(value)
	b.WriteString("}}")
	return b.Bytes(), nil
}

// encodeXML writes the envelope as the root element, its attributes in
// the order servers send them.
func encodeXML(h head, p Payload) ([]byte, error) {
	var b bytes.Buffer
	e := xml.NewEncoder(&b)
	start := xml.StartElement{
		Name: xml.Name{Local: "subsonic-response"},
		Attr: []xml.Attr{
			{Name: xml.Name{Local: "xmlns"}, Value: xmlNamespace},
			{Name: xml.Name{Local: "status"}, Value: h.Status},
			{Name: xml.Name{Local: "version"}, Value: h.Version},
			{Name: xml.Name{Local: "type"}, Value: h.Type},
			{Name: xml.Name{Local: "serverVersion"}, Value: h.ServerVersion},
			{Name: xml.Name{Local: "openSubsonic"}, Value: strconv.FormatBool(h.OpenSubsonic)},
		},
	}
	if err := e.EncodeToken(start); err != nil {
		return nil, fmt.Errorf("encode envelope: %w", err)
	}
	if h.Error != nil {
		if err := e.EncodeElement(h.Error, xml.StartElement{Name: xml.Name{Local: "error"}}); err != nil {
			return nil, fmt.Errorf("encode error element: %w", err)
		}
	}
	if p.Name != "" {
		if err := e.EncodeElement(p.Value, xml.StartElement{Name: xml.Name{Local: p.Name}}); err != nil {
			return nil, fmt.Errorf("encode %s: %w", p.Name, err)
		}
	}
	if err := e.EncodeToken(start.End()); err != nil {
		return nil, fmt.Errorf("close envelope: %w", err)
	}
	if err := e.Flush(); err != nil {
		return nil, fmt.Errorf("flush envelope: %w", err)
	}
	return b.Bytes(), nil
}
