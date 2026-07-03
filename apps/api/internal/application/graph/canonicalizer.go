package graph

import "strings"

type SimpleCanonicalizer struct{}

func NewSimpleCanonicalizer() *SimpleCanonicalizer {
	return &SimpleCanonicalizer{}
}

func (c *SimpleCanonicalizer) Canonicalize(name string) string {
	return strings.ToUpper(strings.TrimSpace(name))
}
