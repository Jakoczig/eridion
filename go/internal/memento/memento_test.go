package memento

import (
	"reflect"
	"testing"
	"time"
)

type leaf struct {
	Known *bool
	Count *int
	Value *float64
	Name  string
}

type outer struct {
	Format string
	Plain  []string
	Leaf   leaf
	Next   *leaf
	ByName map[string]leaf
	ByID   map[int]*leaf
	List   []leaf
	Pair   [2]*int
	Own    own
	OwnPtr *own
	At     *time.Time
	Nested []map[string][]leaf
}

type own struct{ known *bool }

type persistedOwn struct{ FKnown *bool }

func (o own) GobEncode() ([]byte, error) { return Encode(persistedOwn{FKnown: o.known}) }
func (o *own) GobDecode(raw []byte) error {
	var p persistedOwn
	err := Decode(raw, &p)
	o.known = p.FKnown
	return err
}

func ptr[T any](v T) *T { return &v }

func TestKnownZeroSurvives(t *testing.T) {
	zero := leaf{Known: ptr(false), Count: ptr(0), Value: ptr(0.0), Name: "zero"}
	set := leaf{Known: ptr(true), Count: ptr(3), Value: ptr(1.5), Name: "set"}
	mixed := leaf{Count: ptr(0), Name: "mixed"}
	in := outer{
		Format: "f", Plain: []string{"a"}, Leaf: zero, Next: &leaf{Known: ptr(false)},
		ByName: map[string]leaf{"b": zero, "a": set, "c": mixed, "d": {}},
		ByID:   map[int]*leaf{10: &zero, 9: &mixed, 2: &set},
		List:   []leaf{{}, zero, set, mixed},
		Pair:   [2]*int{ptr(0), ptr(4)},
		Own:    own{known: ptr(false)}, OwnPtr: &own{known: ptr(false)},
		At:     ptr(time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)),
		Nested: []map[string][]leaf{{"x": {mixed, zero}}, {"y": {zero}}},
	}
	raw, err := Encode(in)
	if err != nil {
		t.Fatal(err)
	}
	var out outer
	if err = Decode(raw, &out); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(in, out) {
		t.Fatalf("got  %+v\nwant %+v", out, in)
	}
}

func TestUnknownStaysUnknown(t *testing.T) {
	in := outer{Format: "f", List: []leaf{{Name: "nothing known"}}, Pair: [2]*int{ptr(1), ptr(2)}}
	raw, err := Encode(in)
	if err != nil {
		t.Fatal(err)
	}
	var out outer
	if err = Decode(raw, &out); err != nil || !reflect.DeepEqual(in, out) {
		t.Fatalf("%+v (%v)", out, err)
	}
}

func TestForeignPositionsAreRefused(t *testing.T) {
	for _, zeros := range [][][]int{{{99}}, {{6, 5}}, {{-1}}, {{}}, {{1, 0, 0}}} {
		out := outer{Plain: []string{"a"}}
		if err := restore(reflect.ValueOf(&out).Elem(), zeros, 0); err == nil {
			t.Fatalf("%v was accepted", zeros)
		}
	}
}
