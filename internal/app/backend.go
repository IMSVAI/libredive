package app

import "context"

type Backend interface {
	List(ctx context.Context, cursor string, limit int) (Catalog, error)
	Do(ctx context.Context, name, action string, req Request) (Instance, error)
	Events(ctx context.Context, name string, since int64, emit func(Event) error) error
}

type Catalog struct {
	Channels   []Instance `json:"channels"`
	Sessions   []Instance `json:"sessions"`
	Images     []string   `json:"images"`
	Next       string     `json:"next,omitempty"`
	DefaultCWD string     `json:"defaultCwd"`
}

type Instance struct {
	Name          string `json:"name"`
	Title         string `json:"title"`
	Bot           string `json:"bot"`
	Channel       bool   `json:"channel"`
	Image         string `json:"image"`
	CWD           string `json:"cwd"`
	SessionID     string `json:"sessionId"`
	State         string `json:"state"`
	Preview       string `json:"preview"`
	UpdatedAt     string `json:"updatedAt"`
	ConfigOptions any    `json:"configOptions"`
	AutoApprove   bool   `json:"autoApprove"`
}

type Request struct {
	STT         bool         `json:"stt,omitempty"`
	Name        string       `json:"name"`
	Channel     bool         `json:"channel"`
	Image       string       `json:"image"`
	CWD         string       `json:"cwd"`
	SessionID   string       `json:"sessionId"`
	Text        string       `json:"text"`
	Attachments []Attachment `json:"attachments"`
	Interrupt   bool         `json:"interrupt"`
	ConfigID    string       `json:"configId"`
	Value       any          `json:"value"`
	Enabled     bool         `json:"enabled"`
	RequestID   any          `json:"requestId"`
	Cancel      bool         `json:"cancel,omitempty"`
	OptionID    string       `json:"optionId"`
}

type Attachment struct {
	Name     string `json:"name"`
	MimeType string `json:"mimeType"`
	Data     string `json:"data"`
}

type Event struct {
	Replay  bool     `json:"replay,omitempty"`
	Command string   `json:"command,omitempty"`
	Paths   []string `json:"paths,omitempty"`

	Sequence  int64     `json:"sequence"`
	Type      string    `json:"type"`
	ID        string    `json:"id,omitempty"`
	Text      string    `json:"text,omitempty"`
	Kind      string    `json:"kind,omitempty"`
	Title     string    `json:"title,omitempty"`
	Status    string    `json:"status,omitempty"`
	Details   string    `json:"details,omitempty"`
	Image     string    `json:"image,omitempty"`
	RequestID any       `json:"requestId,omitempty"`
	Options   any       `json:"options,omitempty"`
	Instance  *Instance `json:"instance,omitempty"`
}
