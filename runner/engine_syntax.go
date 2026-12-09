//go:build alwaysSyntax

package main

type synEngine struct{}

func newEngine() Engine { return synEngine{} }
func (synEngine) Run(string, func(string)) error {
	return &JSError{Phase: "parse", Name: "SyntaxError"}
}
