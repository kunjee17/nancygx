package nancygx

import "strings"

// UploadConfig bounds multipart parsing and retained file memory per request.
type UploadConfig struct {
	MaxBodyBytes, MaxFileBytes, MemoryBytes int64
	MaxParts                                int
	TempDir                                 string
}

func DefaultUploadConfig() UploadConfig { return UploadConfig{33554432, 16777216, 1048576, 1000, ""} }
func normalizeUploadConfig(v UploadConfig) (UploadConfig, error) {
	d := DefaultUploadConfig()
	if v.MaxBodyBytes == 0 {
		v.MaxBodyBytes = d.MaxBodyBytes
	}
	if v.MaxFileBytes == 0 {
		v.MaxFileBytes = d.MaxFileBytes
	}
	if v.MemoryBytes == 0 {
		v.MemoryBytes = d.MemoryBytes
	}
	if v.MaxParts == 0 {
		v.MaxParts = d.MaxParts
	}
	if v.MaxBodyBytes < 0 || v.MaxBodyBytes > 1073741824 || v.MaxFileBytes < 0 || v.MaxFileBytes > 1073741824 || v.MemoryBytes < 0 || v.MemoryBytes > 1073741824 || v.MaxParts < 0 || v.MaxParts > 1000000 || strings.ContainsRune(v.TempDir, 0) {
		return v, ErrInvalidConfiguration
	}
	return v, nil
}
