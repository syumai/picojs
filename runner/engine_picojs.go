//go:build !null && !alwaysSyntax

package main

import (
	"errors"

	"github.com/syumai/picojs"
)

// picoEngine は、ゼロから書いた最小エンジン（picojs）をランナーにつなぐ。
type picoEngine struct{}

func newEngine() Engine { return picoEngine{} }

func (picoEngine) Run(src string, print func(string)) error {
	prog, err := picojs.Parse(src)
	if err != nil {
		return toJSError("parse", err)
	}
	if err := picojs.Exec(prog, print); err != nil {
		return toJSError("runtime", err)
	}
	return nil
}

func toJSError(phase string, err error) *JSError {
	var se *picojs.SyntaxError
	var ni *picojs.NotImplemented
	var re *picojs.RuntimeError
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
