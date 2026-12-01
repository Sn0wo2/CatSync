package config

import (
	"net/http"

	"github.com/Sn0wo2/CatSync/config/reader"
)

type Config struct {
	Log       Log         `json:"log"                 yaml:"log"`
	Server    Server      `json:"server"              yaml:"server"`
	Modifiers []Modifiers `json:"modifiers,omitempty" yaml:"modifiers,omitempty"`
	Actions   []Action    `json:"actions"             yaml:"actions"`
}

type Log struct {
	Dir        string `json:"dir,omitempty"        yaml:"dir,omitempty"`
	Level      string `json:"level,omitempty"      yaml:"level,omitempty"`
	FileFormat string `json:"fileFormat,omitempty" yaml:"fileFormat,omitempty"`
}

type Server struct {
	Address        string    `json:"address"                  yaml:"address"`
	TLS            ServerTLS `json:"tls,omitzero"             yaml:"tls,omitempty"`
	TrustedProxies []string  `json:"trustedProxies,omitempty" yaml:"trustedProxies,omitempty"`
	ProxyHeader    string    `json:"proxyHeader,omitempty"    yaml:"proxyHeader,omitempty"`
}

type ServerTLS struct {
	Cert string `json:"cert,omitempty" yaml:"cert,omitempty"`
	Key  string `json:"key,omitempty"  yaml:"key,omitempty"`
}

type Modifiers struct {
	ResponseHeader *ActionModifierResponseHeader `json:"actionModifierResponseHeader,omitempty" yaml:"actionModifierResponseHeader,omitempty"`
	Status         *ActionModifierStatus         `json:"actionModifierStatus,omitempty"         yaml:"actionModifierStatus,omitempty"`
	Auth           *ActionModifierAuth           `json:"actionModifierAuth,omitempty"           yaml:"actionModifierAuth,omitempty"`
	Version        *ActionModifierVersion        `json:"actionModifierVersion,omitempty"        yaml:"actionModifierVersion,omitempty"`
	Age            *ActionModifierAge            `json:"actionModifierAge,omitempty"            yaml:"actionModifierAge,omitempty"`
}

type Action struct {
	Route               string     `json:"route,omitempty"              yaml:"route,omitempty"`
	Label               string     `json:"label,omitempty"              yaml:"label,omitempty"`
	SkipGlobalModifiers bool       `json:"skipGlobalModifiers,omitzero" yaml:"skipGlobalModifiers,omitempty"`
	Type                ActionType `json:"type"                         yaml:"type"`

	Modifiers `yaml:",inline"`

	File   *ActionFileData   `json:"file,omitempty"   yaml:"file,omitempty"`
	String *ActionStringData `json:"string,omitempty" yaml:"string,omitempty"`
	Server *ActionServerData `json:"server,omitempty" yaml:"server,omitempty"`
	Reload *ActionReloadData `json:"reload,omitempty" yaml:"reload,omitempty"`
}

type ActionType string

const (
	ActionFile   ActionType = "file"
	ActionString ActionType = "string"
	ActionServer ActionType = "server"
	ActionReload ActionType = "reload"
)

type ActionFileData struct {
	Modifiers `yaml:",inline"`

	Path               string `json:"path"                        yaml:"path"`
	DontSetContentType bool   `json:"dontSetContentType,omitzero" yaml:"dontSetContentType,omitempty"`
}

type ActionServerData struct {
	Modifiers `yaml:",inline"`

	Directory    string         `json:"directory"              yaml:"directory"`
	IndexFiles   []string       `json:"indexFiles,omitempty"   yaml:"indexFiles,omitempty"`
	NotFoundHTML *reader.String `json:"notFoundHTML,omitempty" yaml:"notFoundHTML,omitempty"`
}

type ActionReloadData struct {
	Modifiers `yaml:",inline"`
}

type ActionStringData struct {
	Modifiers `yaml:",inline"`

	Content *reader.String `json:"content,omitempty" yaml:"content,omitempty"`
}

type ActionModifierResponseHeader struct {
	Header   http.Header `json:"header"             yaml:"header"`
	Upstream string      `json:"upstream,omitempty" yaml:"upstream,omitempty"`
}

type ActionModifierStatus struct {
	Status   int    `json:"status,omitzero"    yaml:"status,omitempty"`
	Upstream string `json:"upstream,omitempty" yaml:"upstream,omitempty"`
}

type ActionModifierAuth struct {
	Header          map[string][]string        `json:"header,omitempty"          yaml:"header,omitempty"`
	Query           map[string]string          `json:"query,omitempty"           yaml:"query,omitempty"`
	IPAllowlist     []string                   `json:"ipAllowlist,omitempty"     yaml:"ipAllowlist,omitempty"`
	IPAllowlistFile *reader.String             `json:"ipAllowlistFile,omitempty" yaml:"ipAllowlistFile,omitempty"`
	Fallback        ActionModifierAuthFallback `json:"fallback"                  yaml:"fallback"`
}

type ActionModifierAuthFallback struct {
	Type      AuthFallbackType `json:"type"                yaml:"type"`
	JumpTo    int              `json:"jumpTo,omitzero"     yaml:"jumpTo,omitempty"`
	JumpLabel string           `json:"jumpLabel,omitempty" yaml:"jumpLabel,omitempty"`
}

type AuthFallbackType string

const (
	AuthFallbackJump AuthFallbackType = "jump"
	AuthFallbackNext AuthFallbackType = "next"
)

type ActionModifierVersion struct {
	Placeholder string `json:"placeholder" yaml:"placeholder"`
}

type ActionModifierAge struct {
	Recipients []*reader.String `json:"recipients"      yaml:"recipients"`
	Armor      *bool            `json:"armor,omitempty" yaml:"armor,omitempty"`
}
