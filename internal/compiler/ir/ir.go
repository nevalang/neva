package ir

import (
	"encoding/json"
	"fmt"
)

// Program is a graph where ports are vertices and connections are edges.
//

type Program struct {
	Connections map[PortAddr]PortAddr `json:"-" yaml:"-"`
	// PortTypes maps each non-any outport (and root start port) to its
	// compiler-resolved std/reflect.Type wire message. Nil unless IR generation
	// is configured to emit port types (NEVADEBUG=port_types=1).
	PortTypes map[PortAddr]*Message `json:"-" yaml:"-"`
	// StreamPorts marks declared stream boundaries before graph reduction.
	StreamPorts map[PortAddr]struct{} `json:"-" yaml:"-"`
	Comment     string                `json:"comment,omitempty" yaml:"comment,omitempty"`
	Funcs       []FuncCall            `json:"funcs,omitempty" yaml:"funcs,omitempty"`
}

// MarshalJSON implements custom JSON marshaling for Program
func (p Program) MarshalJSON() ([]byte, error) {
	type programAlias Program // Avoid infinite recursion

	connections := make(map[string]string, len(p.Connections))
	for from, to := range p.Connections {
		connections[from.String()] = to.String()
	}

	//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	return json.Marshal(struct {
		Connections map[string]string `json:"connections,omitempty"`
		programAlias
	}{
		programAlias: programAlias(p),
		Connections:  connections,
	})
}

// MarshalYAML implements custom YAML marshaling for Program
func (p Program) MarshalYAML() (any, error) {
	type serializedConnection struct {
		From string `yaml:"from"`
		To   string `yaml:"to"`
	}

	connections := make([]serializedConnection, 0, len(p.Connections))
	for from, to := range p.Connections {
		connections = append(connections, serializedConnection{
			From: from.String(),
			To:   to.String(),
		})
	}

	return struct {
		Comment     string                 `yaml:"comment,omitempty"`
		Connections []serializedConnection `yaml:"connections,omitempty"`
		Funcs       []FuncCall             `yaml:"funcs,omitempty"`
	}{
		Connections: connections,
		Funcs:       p.Funcs,
		Comment:     p.Comment,
	}, nil
}

// PortAddr is a composite unique identifier for a port.
type PortAddr struct {
	Path    string `json:"path,omitempty" yaml:"path,omitempty"`       // List of upstream nodes including the owner of the port.
	Port    string `json:"port,omitempty" yaml:"port,omitempty"`       // Name of the port.
	Idx     uint8  `json:"idx,omitempty" yaml:"idx,omitempty"`         // Optional index of a slot in array port.
	IsArray bool   `json:"isArray,omitempty" yaml:"isArray,omitempty"` // Flag to indicate that the port is an array.
}

func (p PortAddr) String() string {
	if !p.IsArray {
		return p.Path + ":" + p.Port
	}
	return fmt.Sprintf("%s:%s[%d]", p.Path, p.Port, p.Idx)
}

func (p PortAddr) MarshalJSON() ([]byte, error) {
	//nolint:wrapcheck // TODO(strict-lint phase 1): temporary suppression; remove after strict cleanup.
	return json.Marshal(p.String())
}

func (p PortAddr) MarshalYAML() (any, error) {
	return p.String(), nil
}

// FuncCall describes call of a runtime function.
//

type FuncCall struct {
	Msg *Message `json:"msg,omitempty" yaml:"msg,omitempty"`
	Ref string   `json:"ref,omitempty" yaml:"ref,omitempty"`
	IO  FuncIO   `json:"io" yaml:"io"`
}

// FuncIO is how a runtime function gets access to its ports.
type FuncIO struct {
	In  []PortAddr `json:"in,omitempty" yaml:"in,omitempty"`   // Must be ordered by path -> port -> idx.
	Out []PortAddr `json:"out,omitempty" yaml:"out,omitempty"` // Must be ordered by path -> port -> idx.
}

// Message is a data that can be sent and received.
//

type Message struct {
	Union        UnionMessage       `json:"union" yaml:"union,omitempty"`
	DictOrStruct map[string]Message `json:"map,omitempty" yaml:"map,omitempty"`
	Type         MsgType            `json:"type" yaml:"type"`
	String       string             `json:"str,omitempty" yaml:"str,omitempty"`
	Bytes        []byte             `json:"bytes,omitempty" yaml:"bytes,omitempty"`
	List         []Message          `json:"list,omitempty" yaml:"list,omitempty"`
	Int          int64              `json:"int,omitempty" yaml:"int,omitempty"`
	Float        float64            `json:"float,omitempty" yaml:"float,omitempty"`
	Bool         bool               `json:"bool,omitempty" yaml:"bool,omitempty"`
}

type UnionMessage struct {
	Data *Message `json:"data,omitempty" yaml:"data,omitempty"`
	Tag  string   `json:"tag" yaml:"tag"`
}

// MsgType is an enumeration of message types.
type MsgType string

const (
	MsgTypeBool   MsgType = "bool"
	MsgTypeInt    MsgType = "int"
	MsgTypeFloat  MsgType = "float"
	MsgTypeString MsgType = "string"
	MsgTypeBytes  MsgType = "bytes"
	MsgTypeList   MsgType = "list"
	MsgTypeDict   MsgType = "dict"
	MsgTypeStruct MsgType = "struct"
	MsgTypeUnion  MsgType = "union"
)
