package main

import "testing"

func TestCustomerLabelColorsPersistAndValidate(t *testing.T) {
	f := newFixture(t)
	colors := M{"source": M{"展会": "#527d71"}, "tag": M{"优先联系": "#a47725"}}
	r := f.req("admin", "customers", "POST", M{"name": "颜色测试", "phone": "123", "source": "展会", "tags": []any{"优先联系"}, "labelColors": colors}, nil)
	f.status(r, 200)
	id := s(r.body, "id")
	backup := validateBackup(obj(clone[any](f.snapshot())))
	eq(t, s(obj(obj(find(backup.Customers, id)["labelColors"])["source"]), "展会"), "#527d71")
	f.status(f.req("admin", "customers/"+id, "PATCH", M{"name": "颜色测试", "phone": "123", "labelColors": M{"tag": M{"坏颜色": "red"}}}, nil), 400)
	eq(t, s(obj(obj(find(f.snapshot().Customers, id)["labelColors"])["tag"]), "优先联系"), "#a47725")
}
