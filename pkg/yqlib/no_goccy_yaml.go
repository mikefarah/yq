//go:build yq_noyaml

package yqlib

func NewGoccyYAMLDecoder() Decoder {
	return nil
}
