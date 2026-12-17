package nancygx

import (
	"fmt"
	"reflect"
	"strings"
	"time"
)

// JSONConfig stores serializer policy. Runtime binding/formatting is a later adapter.
type JSONConfig struct {
	Encoding                                               string
	RetainCasing, SerializeEnumToString, ExcludeNullValues bool
	MaxBodyBytes                                           int64
	MaxDepth                                               int
}

func DefaultJSONConfig() JSONConfig {
	return JSONConfig{Encoding: "utf-8", MaxBodyBytes: 1048576, MaxDepth: 64}
}

// XMLConfig stores future XML adapter policy.
type XMLConfig struct {
	Encoding        string
	EncodingEnabled bool
	MaxBodyBytes    int64
	MaxDepth        int
}

func DefaultXMLConfig() XMLConfig {
	return XMLConfig{Encoding: "utf-8", MaxBodyBytes: 1048576, MaxDepth: 64}
}

type ViewConfig struct{ RuntimeDiscovery, RuntimeUpdates bool }

func DefaultViewConfig() ViewConfig { return ViewConfig{} }

type TracingConfig struct{ Enabled, DisplayErrorTraces bool }

func DefaultTracingConfig() TracingConfig { return TracingConfig{} }

type DiagnosticsConfig struct {
	Enabled                    bool
	Password, Path, CookieName string
	SlidingTimeout             time.Duration
}

func DefaultDiagnosticsConfig() DiagnosticsConfig {
	return DiagnosticsConfig{Path: "/_Nancy", CookieName: "__ncd", SlidingTimeout: 15 * time.Minute}
}

// RequestConfig limits nonempty encoded query pairs, including repeated keys.
type RequestConfig struct{ ParameterLimit int }

func DefaultRequestConfig() RequestConfig { return RequestConfig{ParameterLimit: 1000} }
func builtinConfiguration() configurationRegistry {
	r := make(configurationRegistry)
	for _, v := range []any{DefaultJSONConfig(), DefaultXMLConfig(), DefaultViewConfig(), DefaultTracingConfig(), DefaultDiagnosticsConfig(), RoutingConfig{}, DefaultRequestConfig(), DefaultAdmissionConfig(), DefaultBindingConfig(), DefaultUploadConfig()} {
		r[reflect.TypeOf(v)] = configurationBinding{value: ValueOf(v), builtin: true}
	}
	return r
}
func normalizeConfiguration(value any) (any, error) {
	switch v := value.(type) {
	case UploadConfig:
		return normalizeUploadConfig(v)
	case BindingConfig:
		return normalizeBindingConfig(v)
	case AdmissionConfig:
		return v, validateAdmission(v)
	case JSONConfig:
		e := normalizeBodyConfiguration(&v.Encoding, &v.MaxBodyBytes, &v.MaxDepth)
		return v, e
	case XMLConfig:
		e := normalizeBodyConfiguration(&v.Encoding, &v.MaxBodyBytes, &v.MaxDepth)
		return v, e
	case RequestConfig:
		if v.ParameterLimit == 0 {
			v = DefaultRequestConfig()
		}
		if v.ParameterLimit < 0 || v.ParameterLimit > 1000000 {
			return nil, ErrInvalidConfiguration
		}
		return v, nil
	case DiagnosticsConfig:
		return normalizeDiagnostics(v)
	case RoutingConfig:
		if v.PathPolicy > NancyPath {
			return nil, ErrInvalidConfiguration
		}
	}
	if validator, ok := value.(ConfigurationValidator); ok {
		if err := validator.ValidateConfiguration(); err != nil {
			return nil, fmt.Errorf("%w: validator: %w", ErrInvalidConfiguration, err)
		}
	}
	return value, nil
}
func normalizeBodyConfiguration(encoding *string, bytes *int64, depth *int) error {
	switch strings.ToLower(*encoding) {
	case "", "utf8", "utf-8":
		*encoding = "utf-8"
	default:
		return ErrInvalidConfiguration
	}
	if *bytes == 0 {
		*bytes = 1048576
	}
	if *depth == 0 {
		*depth = 64
	}
	if *bytes < 0 || *depth < 0 || *depth > 10000 {
		return ErrInvalidConfiguration
	}
	return nil
}
func normalizeDiagnostics(v DiagnosticsConfig) (any, error) {
	d := DefaultDiagnosticsConfig()
	if v.Path == "" {
		v.Path = d.Path
	}
	if v.CookieName == "" {
		v.CookieName = d.CookieName
	}
	if v.SlidingTimeout == 0 {
		v.SlidingTimeout = d.SlidingTimeout
	}
	if v.SlidingTimeout < 0 || !headerNameValid(v.CookieName) {
		return nil, ErrInvalidConfiguration
	}
	if _, err := ExpandPath(v.Path, "~/"); err != nil {
		return nil, ErrInvalidConfiguration
	}
	return v, nil
}
