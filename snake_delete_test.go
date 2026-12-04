package snake

import (
	"reflect"
	"testing"
)

func TestPageDelete(t *testing.T) {
	var w = make(map[string]interface{})
	w["id"] = 1
	w["stock"] = 10
	w["version"] = 2
	w["name like "] = "%手机%"
	deleteSnake := NewDeleteSnake().Table("t1").Where(w).BuildSql()
	if got, want := deleteSnake.GetSql(), "delete from t1 where (id = ? and name like ? and stock = ? and version = ?)"; got != want {
		t.Fatalf("SQL = %q, want %q", got, want)
	}
	if got, want := deleteSnake.GetSqlParams(), []interface{}{int64(1), "%手机%", int64(10), int64(2)}; !reflect.DeepEqual(got, want) {
		t.Fatalf("params = %#v, want %#v", got, want)
	}

}
