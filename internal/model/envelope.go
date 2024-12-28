package model

type EventEnvelope struct {
	Meta     Meta     `json:"meta"`
	Actor    Actor    `json:"actor"`
	Action   Action   `json:"action"`
	Resource Resource `json:"resource"`
	Context  Context  `json:"context"`
	Data     Data     `json:"data"`
}

type Meta struct {
	EventId       string `json:"event_id"`
	TenantId      string `json:"tenant_id"`
	Service       string `json:"service"`
	Env           string `json:"env"`
	Schema        string `json:"schema"`
	Version       int    `json:"version"`
	OccurredAt    string `json:"occurred_at"`
	PublishedAt   string `json:"published_at"`
	TraceId       string `json:"trace_id"`
	SpanId        string `json:"span_id"`
	CorrelationId string `json:"correlation_id"`
}

type Actor struct {
	Type      string `json:"type"`
	Id        string `json:"id"`
	Ip        string `json:"ip"`
	UserAgent string `json:"user_agent"`
}

type Action struct {
	Type   string `json:"type"`
	Name   string `json:"name"`
	Result string `json:"result"`
	Reason string `json:"reason"`
}

type Resource struct {
	Type       string `json:"type"`
	Id         string `json:"id"`
	ParentType string `json:"parent_type"`
	ParentId   string `json:"parent_id"`
}

type Context struct {
	Region      string            `json:"region"`
	Tags        []string          `json:"tags"`
	Attributes  map[string]string `json:"attributes"`
}

type Data struct {
	Before map[string]interface{} `json:"before"`
	After  map[string]interface{} `json:"after"`
}

var ActionTypes = map[string]bool{
	"CREATE": true, "UPDATE": true, "DELETE": true, "READ": true,
	"LOGIN": true, "LOGOUT": true, "EXPORT": true, "PERMISSION_CHANGE": true,
}

var ActionResults = map[string]bool{
	"SUCCESS": true, "FAILURE": true,
}

var ActorTypes = map[string]bool{
	"user": true, "service": true,
}
