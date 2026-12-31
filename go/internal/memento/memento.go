// Package memento encodes the private durable reducer states. It is gob with
// one correction: gob leaves out a pointer to a zero value, so a known false
// or 0 (no biological signals, not landable, nobody had set foot here) came
// back as unknown after every restart. Those positions are stored beside the
// state and restored with it.
package memento

import (
	"bytes"
	"encoding"
	"encoding/gob"
	"errors"
	"fmt"
	"io"
	"reflect"
	"sort"
	"sync"
)

// Encode writes v, a struct, followed by the positions of its pointers to
// zero values when it has any.
func Encode(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := gob.NewEncoder(&b)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	var zeros [][]int
	collect(reflect.ValueOf(v), nil, &zeros)
	if len(zeros) > 0 {
		if err := enc.Encode(zeros); err != nil {
			return nil, err
		}
	}
	return b.Bytes(), nil
}

// Decode reads what Encode wrote into v, a pointer to a struct.
func Decode(raw []byte, v any) error {
	dec := gob.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(v); err != nil {
		return err
	}
	var zeros [][]int
	if err := dec.Decode(&zeros); err == io.EOF {
		return nil
	} else if err != nil {
		return err
	}
	return restore(reflect.ValueOf(v).Elem(), zeros, 0)
}

// A position is the path from the root: the field number in a struct, the
// index in a slice or array, the rank of the sorted key in a map. Pointers
// on the way take no step.
func collect(v reflect.Value, path []int, out *[][]int) {
	if !carries(v.Type()) {
		return
	}
	step := func(i int, child reflect.Value) {
		collect(child, append(path[:len(path):len(path)], i), out)
	}
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return
		}
		if omitted(v.Elem()) {
			*out = append(*out, path)
			return
		}
		if !encodesItself(v.Type().Elem()) {
			collect(v.Elem(), path, out)
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				step(i, v.Field(i))
			}
		}
	case reflect.Slice, reflect.Array:
		for i := range v.Len() {
			step(i, v.Index(i))
		}
	case reflect.Map:
		for i, key := range sortedKeys(v) {
			step(i, v.MapIndex(key))
		}
	}
}

var errPosition = errors.New("Cached state does not match its recorded positions")

// restore applies positions, which are in walking order, at one depth.
func restore(v reflect.Value, zeros [][]int, depth int) error {
	if v.Kind() == reflect.Pointer {
		if v.IsNil() {
			v.Set(reflect.New(v.Type().Elem()))
		}
		if len(zeros) > 0 && len(zeros[0]) == depth {
			zeros = zeros[1:]
		}
		if len(zeros) == 0 {
			return nil
		}
		return restore(v.Elem(), zeros, depth)
	}
	var keys []reflect.Value
	if v.Kind() == reflect.Map {
		keys = sortedKeys(v)
	}
	for len(zeros) > 0 {
		if len(zeros[0]) <= depth {
			return errPosition
		}
		at, n := zeros[0][depth], 1
		for n < len(zeros) && len(zeros[n]) > depth && zeros[n][depth] == at {
			n++
		}
		var err error
		switch {
		case at < 0:
			err = errPosition
		case v.Kind() == reflect.Struct && at < v.NumField() && v.Type().Field(at).IsExported():
			err = restore(v.Field(at), zeros[:n], depth+1)
		case (v.Kind() == reflect.Slice || v.Kind() == reflect.Array) && at < v.Len():
			err = restore(v.Index(at), zeros[:n], depth+1)
		case v.Kind() == reflect.Map && at < len(keys):
			value := reflect.New(v.Type().Elem()).Elem()
			value.Set(v.MapIndex(keys[at]))
			if err = restore(value, zeros[:n], depth+1); err == nil {
				v.SetMapIndex(keys[at], value)
			}
		default:
			err = errPosition
		}
		if err != nil {
			return err
		}
		zeros = zeros[n:]
	}
	return nil
}

// omitted reports whether gob leaves out a pointer to v.
func omitted(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Float32, reflect.Float64:
		return v.Float() == 0
	case reflect.Slice, reflect.Map:
		return v.Len() == 0
	}
	return v.IsZero()
}

func sortedKeys(v reflect.Value) []reflect.Value {
	keys := v.MapKeys()
	if v.Type().Key().Kind() == reflect.String {
		sort.Slice(keys, func(i, j int) bool { return keys[i].String() < keys[j].String() })
		return keys
	}
	names := make(map[reflect.Value]string, len(keys))
	for _, key := range keys {
		names[key] = fmt.Sprintf("%#v", key.Interface())
	}
	sort.Slice(keys, func(i, j int) bool { return names[keys[i]] < names[keys[j]] })
	return keys
}

var (
	gobEncoder    = reflect.TypeFor[gob.GobEncoder]()
	binaryEncoder = reflect.TypeFor[encoding.BinaryMarshaler]()
)

// encodesItself: gob hands such a type its own encoding (the reducer states
// themselves, time.Time), which is responsible for its content.
func encodesItself(t reflect.Type) bool {
	p := reflect.PointerTo(t)
	return p.Implements(gobEncoder) || p.Implements(binaryEncoder)
}

var carrying sync.Map // reflect.Type → bool

// carries reports whether a value of this type can hold a pointer gob sees.
// Most state holds none, and is then never walked.
func carries(t reflect.Type) bool {
	if known, ok := carrying.Load(t); ok {
		return known.(bool)
	}
	found := reaches(t, map[reflect.Type]bool{})
	carrying.Store(t, found)
	return found
}

func reaches(t reflect.Type, seen map[reflect.Type]bool) bool {
	if seen[t] {
		return false
	}
	seen[t] = true
	switch t.Kind() {
	case reflect.Pointer:
		return true
	case reflect.Slice, reflect.Array, reflect.Map:
		return !encodesItself(t) && reaches(t.Elem(), seen)
	case reflect.Struct:
		if encodesItself(t) {
			return false
		}
		for i := range t.NumField() {
			if f := t.Field(i); f.IsExported() && reaches(f.Type, seen) {
				return true
			}
		}
	}
	return false
}
