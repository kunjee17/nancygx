package nancygx

// BeforeHandler can halt request execution with a response.
type BeforeHandler func(*Context) (*Response, error)
type AfterHandler func(*Context) error
type ErrorHandler func(*Context, *ExecutionError) (*Response, error)
type PipelineHook interface {
	BeforeHandler | AfterHandler | ErrorHandler
}

// Pipeline is an immutable ordered collection. Its zero value is usable.
type Pipeline[T PipelineHook] struct{ items []namedHook[T] }

func (p Pipeline[T]) Remove(name string) Pipeline[T] {
	out := Pipeline[T]{}
	for _, h := range p.items {
		if h.name != name {
			out.items = append(out.items, h)
		}
	}
	return out
}
func (p Pipeline[T]) insert(anchor, name string, fn T, mode int) Pipeline[T] {
	if !validID(name) || len(name) > 256 || fn == nil {
		panic(ErrInvalidRegistration)
	}
	q := p.Remove(name)
	index := 0
	if mode == 1 || mode == 3 {
		index = len(q.items)
	}
	if mode >= 2 {
		for i, h := range q.items {
			if h.name == anchor {
				index = i
				if mode == 3 {
					index++
				}
				break
			}
		}
	}
	q.items = append(q.items, namedHook[T]{})
	copy(q.items[index+1:], q.items[index:])
	q.items[index] = namedHook[T]{name, fn}
	return q
}
func (p Pipeline[T]) Add(name string, fn T) Pipeline[T]     { return p.insert("", name, fn, 1) }
func (p Pipeline[T]) Prepend(name string, fn T) Pipeline[T] { return p.insert("", name, fn, 0) }
func (p Pipeline[T]) InsertBefore(anchor, name string, fn T) Pipeline[T] {
	return p.insert(anchor, name, fn, 2)
}
func (p Pipeline[T]) InsertAfter(anchor, name string, fn T) Pipeline[T] {
	return p.insert(anchor, name, fn, 3)
}
func (p Pipeline[T]) Replace(name string, fn T) Pipeline[T] {
	for _, h := range p.items {
		if h.name == name {
			q := Pipeline[T]{registerHook(p.items, name, fn, true)}
			return q
		}
	}
	panic(ErrInvalidRegistration)
}

type Pipelines struct {
	Before  Pipeline[BeforeHandler]
	After   Pipeline[AfterHandler]
	OnError Pipeline[ErrorHandler]
}

func (n *Nancy) WithApplicationPipelines(p Pipelines) *Nancy {
	s := n.Clone()
	s.pipelines = p
	return s
}
func (n *Nancy) WithModulePipelines(p Pipelines) *Nancy {
	s := n.Clone()
	s.modulePipelines = p
	for i := range s.routes {
		if s.routes[i].local {
			s.routes[i].pipelines = p
		}
	}
	return s
}
func mergePipeline[T PipelineHook](a, b Pipeline[T]) Pipeline[T] {
	for _, h := range b.items {
		a = a.Add(h.name, h.hook)
	}
	return a
}
func mergePipelines(a, b Pipelines) Pipelines {
	return Pipelines{mergePipeline(a.Before, b.Before), mergePipeline(a.After, b.After), mergePipeline(a.OnError, b.OnError)}
}

type StatusCodeHandler func(*Context) (*Response, error)

func (n *Nancy) WithStatusCodeHandler(name string, f StatusCodeHandler) *Nancy {
	s := n.Clone()
	s.statusHandlers = registerHook(s.statusHandlers, name, f, false)
	return s
}
func (n *Nancy) ReplaceStatusCodeHandler(name string, f StatusCodeHandler) *Nancy {
	s := n.Clone()
	s.statusHandlers = registerHook(s.statusHandlers, name, f, true)
	return s
}
func (n *Nancy) RemoveStatusCodeHandler(name string) *Nancy {
	s := n.Clone()
	s.statusHandlers = nil
	for _, h := range n.statusHandlers {
		if h.name != name {
			s.statusHandlers = append(s.statusHandlers, h)
		}
	}
	return s
}
