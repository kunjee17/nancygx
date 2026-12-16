package main

import n "github.com/kunjee17/nancygx"

type documentation struct{ Summary string }

func main() {
	app := n.New("/items").WithID("items").Get("/{id:int}", func(c *n.Context) string {
		doc, _ := n.Metadata[documentation](c.Route)
		return doc.Summary + ": " + c.Params["id"]
	}, n.Named("read"), n.Description("Read item"))
	app = app.WithMetadataModule(n.MetadataModule{ModuleID: "items", Routes: map[string]n.MetadataFactory{
		"read": func(r n.Route) (any, error) { return documentation{"Read " + r.Path}, nil },
	}})
	if err := app.Run(":8080"); err != nil {
		panic(err)
	}
}
