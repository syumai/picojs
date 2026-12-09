//go:build null

package main

type nullEngine struct{}

func newEngine() Engine                           { return nullEngine{} }
func (nullEngine) Run(string, func(string)) error { return nil } // 何もしない
