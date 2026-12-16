// Package corefixture exports ordinary factories for external composition tests.
package corefixture

import nancy "github.com/kunjee17/nancygx"

func Module() (*nancy.Nancy, error) {
	return nancy.New("/external").Get("/", func() string { return "external" }), nil
}
func Extension(app *nancy.Nancy) (*nancy.Nancy, error) {
	return app.Get("/extended", func() string { return "extended" }), nil
}
