package nancygx

import "fmt"

// ModuleFactory is called once per build of a surviving registration.
type ModuleFactory func() (*Nancy, error)

// Extension transforms a build snapshot after all modules have been included.
type Extension func(*Nancy) (*Nancy, error)
type moduleRegistration struct {
	id      string
	factory ModuleFactory
}
type extensionRegistration struct {
	id      string
	factory Extension
}

// Catalog is an optional immutable builder. Module and extension IDs have independent namespaces.
type Catalog struct {
	modules    []moduleRegistration
	extensions []extensionRegistration
}

func NewCatalog() *Catalog { return &Catalog{} }
func (c *Catalog) clone() *Catalog {
	return &Catalog{append([]moduleRegistration(nil), c.modules...), append([]extensionRegistration(nil), c.extensions...)}
}
func (c *Catalog) Module(id string, f ModuleFactory) *Catalog        { return c.module(id, f, false) }
func (c *Catalog) ReplaceModule(id string, f ModuleFactory) *Catalog { return c.module(id, f, true) }
func (c *Catalog) module(id string, f ModuleFactory, replace bool) *Catalog {
	requireID(id)
	if f == nil {
		panic(fmt.Errorf("%w: module %q nil factory", ErrInvalidRegistration, id))
	}
	s := c.clone()
	for i, r := range s.modules {
		if r.id == id {
			if !replace {
				panic(fmt.Errorf("%w: %q", ErrDuplicateModule, id))
			}
			s.modules[i].factory = f
			return s
		}
	}
	if replace {
		panic(fmt.Errorf("%w: unknown module %q", ErrInvalidRegistration, id))
	}
	s.modules = append(s.modules, moduleRegistration{id, f})
	return s
}
func (c *Catalog) Extension(id string, f Extension) *Catalog        { return c.extension(id, f, false) }
func (c *Catalog) ReplaceExtension(id string, f Extension) *Catalog { return c.extension(id, f, true) }
func (c *Catalog) extension(id string, f Extension, replace bool) *Catalog {
	requireID(id)
	if f == nil {
		panic(fmt.Errorf("%w: extension %q nil factory", ErrInvalidRegistration, id))
	}
	s := c.clone()
	for i, r := range s.extensions {
		if r.id == id {
			if !replace {
				panic(fmt.Errorf("%w: duplicate extension %q", ErrInvalidRegistration, id))
			}
			s.extensions[i].factory = f
			return s
		}
	}
	if replace {
		panic(fmt.Errorf("%w: unknown extension %q", ErrInvalidRegistration, id))
	}
	s.extensions = append(s.extensions, extensionRegistration{id, f})
	return s
}

// Build completes registration synchronously; success is an immediately usable handler.
func (c *Catalog) Build(base *Nancy) (app *Nancy, err error) {
	registration := "base"
	defer func() {
		if p := recover(); p != nil {
			if cause, ok := p.(error); ok {
				err = fmt.Errorf("catalog %s: %w", registration, cause)
			} else {
				err = fmt.Errorf("catalog %s: %w: panic", registration, ErrInvalidRegistration)
			}
			app = nil
		}
	}()
	if base == nil {
		return nil, fmt.Errorf("%w: nil base", ErrInvalidModule)
	}
	app = base.Clone()
	for _, r := range c.modules {
		registration = "module " + r.id
		app, err = buildModule(app, r)
		if err != nil {
			return nil, fmt.Errorf("catalog %s: %w", registration, err)
		}
	}
	for _, r := range c.extensions {
		registration = "extension " + r.id
		app, err = buildExtension(app, r)
		if err != nil {
			return nil, fmt.Errorf("catalog %s: %w", registration, err)
		}
	}
	return app, nil
}
func buildModule(app *Nancy, r moduleRegistration) (*Nancy, error) {
	m, err := r.factory()
	if err != nil {
		return nil, err
	}
	if m == nil {
		return nil, fmt.Errorf("%w: nil module result", ErrInvalidModule)
	}
	if m.ID() != "" && m.ID() != r.id {
		return nil, fmt.Errorf("%w: conflicting ID", ErrInvalidModule)
	}
	return app.Include(m.WithID(r.id)), nil
}
func buildExtension(app *Nancy, r extensionRegistration) (*Nancy, error) {
	next, err := r.factory(app.Clone())
	if err != nil {
		return nil, err
	}
	if next == nil {
		return nil, fmt.Errorf("%w: nil extension result", ErrInvalidRegistration)
	}
	return next.Clone(), nil
}
