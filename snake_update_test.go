package snake

import (
	"reflect"
	"testing"
)

func TestPageUpdate(t *testing.T) {
	var stock = 10
	var field = make(map[string]interface{})
	field["name"] = "xiaoming"
	field["stock"] = stock - 1
	field["version"] = 3
	field["ff"] = IsNull
	var w = make(map[string]interface{})
	w["id"] = 1
	w["stock"] = stock
	w["version"] = 2
	updateSnake := NewUpdateSnake().Table("t1").Update(field).Where(w).BuildSql()
	if got, want := updateSnake.GetSql(), "update t1 set ff = NULL, name = ?, stock = ?, version = ? where (id = ? and stock = ? and version = ?)"; got != want {
		t.Fatalf("SQL = %q, want %q", got, want)
	}
	if got, want := updateSnake.GetSqlParams(), []interface{}{"xiaoming", int64(9), int64(3), int64(1), int64(10), int64(2)}; !reflect.DeepEqual(got, want) {
		t.Fatalf("params = %#v, want %#v", got, want)
	}

}
