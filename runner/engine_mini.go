//go:build !null && !alwaysSyntax

package main

import (
	"errors"

	"github.com/syumai/minimum-js-engine/minijs"
)

// miniEngine は、ゼロから書いた最小エンジン（minijs）をランナーにつなぐ。
type miniEngine struct{}

func newEngine() Engine { return miniEngine{} }

func (miniEngine) Run(src string, print func(string)) error {
	prog, err := minijs.Parse(src)
	if err != nil {
		return toJSError("parse", err)
	}
	if err := minijs.Exec(prog, print); err != nil {
		return toJSError("runtime", err)
	}
	return nil
}

func toJSError(phase string, err error) *JSError {
	var se *minijs.SyntaxError
	var ni *minijs.NotImplemented
	var re *minijs.RuntimeError
	switch {
	case errors.As(err, &se):
		return &JSError{Phase: phase, Name: "SyntaxError", Msg: se.Msg}
	case errors.As(err, &ni):
		// SyntaxError と区別する。negative テストに偽って合格しないように
		return &JSError{Phase: phase, Name: "NotImplemented", Msg: ni.Msg}
	case errors.As(err, &re):
		return &JSError{Phase: phase, Name: re.Name, Msg: re.Msg}
	}
	return &JSError{Phase: phase, Name: "?", Msg: err.Error()}
}
