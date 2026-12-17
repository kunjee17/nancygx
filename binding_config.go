package nancygx

// BindingConfig bounds request model binding independently of serializer policy.
type BindingConfig struct {
	MaxFormBytes, MaxQueryBytes                int64
	MaxDepth, MaxFields, MaxCollectionElements int
}

func DefaultBindingConfig() BindingConfig { return BindingConfig{1048576, 1048576, 64, 1000, 1000} }
func normalizeBindingConfig(v BindingConfig) (BindingConfig, error) {
	d := DefaultBindingConfig()
	if v.MaxFormBytes == 0 {
		v.MaxFormBytes = d.MaxFormBytes
	}
	if v.MaxQueryBytes == 0 {
		v.MaxQueryBytes = d.MaxQueryBytes
	}
	if v.MaxDepth == 0 {
		v.MaxDepth = d.MaxDepth
	}
	if v.MaxFields == 0 {
		v.MaxFields = d.MaxFields
	}
	if v.MaxCollectionElements == 0 {
		v.MaxCollectionElements = d.MaxCollectionElements
	}
	if v.MaxFormBytes < 0 || v.MaxFormBytes > 1073741824 || v.MaxQueryBytes < 0 || v.MaxQueryBytes > 1073741824 || v.MaxDepth < 0 || v.MaxDepth > 256 || v.MaxFields < 0 || v.MaxFields > 1000000 || v.MaxCollectionElements < 0 || v.MaxCollectionElements > 1000000 {
		return v, ErrInvalidConfiguration
	}
	return v, nil
}

// BindingOptions controls presence-aware updates. Exclude uses exported Go paths.
type BindingOptions struct {
	NoOverwrite, BodyOnly, IgnoreErrors bool
	Exclude                             []string
}
