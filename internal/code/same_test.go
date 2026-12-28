package code

import (
	"reflect"
	"testing"
	"testing/fstest"
)

func TestSameCodeSameResult(t *testing.T) {
	root := fstest.MapFS{
		"package.json": {Data: []byte(`{"dependencies":{"a":"1.0.0"}}`)},
		"package-lock.json": {Data: []byte(`{"packages":{
"node_modules/a": {"version":"1.0.0"},
"node_modules/ms": {"version":"2.0.0"},
"node_modules/b/node_modules/ms": {"version":"2.0.0"},
"node_modules/c/node_modules/ms": {"version":"2.0.0"}}}`)},
		"shop/models.py": {Data: []byte(`from django.db import models
class Cart(models.Model):
    owner = models.ForeignKey(settings.AUTH_USER_MODEL)
class Order(models.Model):
    owner = models.ForeignKey(settings.AUTH_USER_MODEL)
class Review(models.Model):
    author = models.ForeignKey(settings.AUTH_USER_MODEL)
`)},
	}
	first, err := AnalyzeFS(t.Context(), root)
	if err != nil || len(first.Data) != 4 || len(first.Packages) != 4 {
		t.Fatal(err, first.Data, first.Packages)
	}
	for range 20 {
		if r, _ := AnalyzeFS(t.Context(), root); !reflect.DeepEqual(r.Data, first.Data) || !reflect.DeepEqual(r.Packages, first.Packages) {
			t.Fatal("the same code gives another result:", r.Data, r.Packages)
		}
	}
}
