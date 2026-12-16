package nancygx_test

import (
	"fmt"
	n "github.com/kunjee17/nancygx"
	"github.com/kunjee17/nancygx/nancytest"
	"sync"
	"testing"
)

func TestMetadataPublicInstrumentation(t *testing.T) {
	type label struct{ Text string }
	base := n.New("/api").WithID("api").Get("/{id}", func(c *n.Context) string {
		v, ok := n.Metadata[label](c.Route)
		if !ok {
			return "missing"
		}
		return fmt.Sprintf("%s:%s:%s:%s:%s:%s:%s", c.Route.Name, c.Route.Description, c.Route.Method, c.Route.Path, c.Route.ModuleID, c.Route.Module, v.Text)
	}, n.Named("read"), n.Description("Read"))
	app := n.New("/").Include(base).WithMetadataModule(n.MetadataModule{ModuleID: "api", Routes: map[string]n.MetadataFactory{"read": func(r n.Route) (any, error) { return label{r.Path}, nil }}})
	routes := app.Routes()
	routes[0].Name = "mutated"
	modules := app.Modules()
	modules[1].Routes[0] = n.Route{}
	var wg sync.WaitGroup
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r, err := nancytest.New(app).Request("GET", fmt.Sprintf("/api/%d", i)).Do()
			if err != nil {
				t.Error(err)
				return
			}
			if r.Response.StatusCode != 200 || string(r.Body) != "read:Read:GET:/api/{id}:api:/api:/api/{id}" {
				t.Errorf("%+v", r)
			}
		}(i)
	}
	wg.Wait()
}
