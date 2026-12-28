package yaml

import "testing"

func TestRead(t *testing.T) {
	doc := Read("paths:\n  /items:\n    get:\n      description: |\n        any: text\n      deprecated: true\n      tags: [a, 'b']\n")
	get := doc.At("paths").At("/items").At("get")
	if get.At("deprecated").Value != "true" || len(get.At("tags").Inside) != 2 || get.At("any").Line != 0 {
		t.Errorf("get = %+v", get)
	}
}
