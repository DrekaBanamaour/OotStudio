package core

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestMerge3(t *testing.T) {
	v := func(s string) (o any) { _ = json.Unmarshal([]byte(s), &o); return }
	got := merge3(
		v(`{"name":"Mine","n":1,"l":[{"id":"a","x":5},{"id":"b","x":1},{"id":"new","x":9}],"own":true}`),
		v(`{"name":"Old","n":1,"l":[{"id":"a","x":1,"y":1},{"id":"b","x":1}],"gone":1}`),
		v(`{"name":"Old","n":2,"l":[{"id":"a","x":1,"y":2},{"id":"c","x":3}],"sky":[1]}`))
	want := v(`{"name":"Mine","n":2,"l":[{"id":"a","x":5,"y":2},{"id":"new","x":9},{"id":"c","x":3}],"own":true,"sky":[1]}`)
	if !reflect.DeepEqual(got, want) {
		b, _ := json.Marshal(got)
		t.Errorf("%s", b)
	}
}
