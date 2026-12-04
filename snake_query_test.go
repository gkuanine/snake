package snake

import (
	"reflect"
	"testing"
)

func TestLeftJoinLegacyAndBoundArguments(t *testing.T) {
	legacy, err := NewQuerySnake().
		Select("d.id").
		Table("device d").
		LeftJoin("event e", "e.device_id = d.id").
		BuildSqlE()
	if err != nil {
		t.Fatalf("build legacy LEFT JOIN: %v", err)
	}
	if got, want := legacy.GetSql(), "select d.id from device d left join event e on e.device_id = d.id"; got != want {
		t.Fatalf("legacy SQL = %q, want %q", got, want)
	}
	if got := legacy.GetSqlParams(); len(got) != 0 {
		t.Fatalf("legacy params = %#v, want none", got)
	}

	parameterized, err := NewQuerySnake().
		Select("d.id").
		Table("device d").
		LeftJoin("event e", "e.device_id = d.id AND e.status = ?", 1).
		Where(Linker_AND, map[string]interface{}{"d.tenant_id": 23}).
		BuildSqlE()
	if err != nil {
		t.Fatalf("build parameterized LEFT JOIN: %v", err)
	}
	if got, want := parameterized.GetSql(), "select d.id from device d left join event e on e.device_id = d.id AND e.status = ? where (d.tenant_id = ?)"; got != want {
		t.Fatalf("parameterized SQL = %q, want %q", got, want)
	}
	if got, want := parameterized.GetSqlParams(), []interface{}{1, int64(23)}; !reflect.DeepEqual(got, want) {
		t.Fatalf("parameterized params = %#v, want %#v", got, want)
	}
}

func TestUnionAllWithOuterOrderAndPagination(t *testing.T) {
	query, err := NewQuerySnake().
		Select("id, name").
		From("device").
		Where(Linker_AND, map[string]interface{}{"status": 1}).
		UnionAll(NewQuerySnake().
			Select("id, name").
			From("device_archive").
			Where(Linker_AND, map[string]interface{}{"status": 2})).
		Order("id desc").
		Limit(10).
		Offset(20).
		BuildSqlE()
	if err != nil {
		t.Fatalf("build UNION ALL query: %v", err)
	}

	if got, want := query.GetSql(), "(select id, name from device where (status = ?)) union all (select id, name from device_archive where (status = ?)) order by id desc limit 20,10"; got != want {
		t.Fatalf("UNION ALL SQL = %q, want %q", got, want)
	}
	if got, want := query.GetSqlParams(), []interface{}{int64(1), int64(2)}; !reflect.DeepEqual(got, want) {
		t.Fatalf("UNION ALL params = %#v, want %#v", got, want)
	}
}

func TestUnionRemovesDuplicatesInSQL(t *testing.T) {
	query, err := NewQuerySnake().
		Select("id").
		From("device").
		Union(NewQuerySnake().Select("id").From("device_archive")).
		BuildSqlE()
	if err != nil {
		t.Fatalf("build UNION query: %v", err)
	}
	if got, want := query.GetSql(), "(select id from device) union (select id from device_archive)"; got != want {
		t.Fatalf("UNION SQL = %q, want %q", got, want)
	}
}

func TestPageAnd(t *testing.T) {
	var userId = 1
	var status = 2
	var keyword = "nice"
	var pageSize int = 10
	var pageNumber int = 3
	var m = make(map[string]interface{})
	m["t2.user_id"] = userId
	if status != 0 {
		m["t2.status"] = status
	}
	m["t1.title like"] = "%" + keyword + "%"
	var querySnake = NewQuerySnake().Select("count(1)").
		Table("table1 t1").
		LeftJoin("table2 "+" t2 on t2.id = t1.order_id").
		Where(Linker_AND, m).Order("t1.id desc").
		Limit(pageSize).
		Offset(pageSize * (pageNumber - 1)).
		BuildSql()
	if got, want := querySnake.GetSql(), "select count(1) from table1 t1 left join table2  t2 on t2.id = t1.order_id where (t1.title like ? and t2.status = ? and t2.user_id = ?) order by t1.id desc limit 20,10"; got != want {
		t.Fatalf("SQL = %q, want %q", got, want)
	}
	if got, want := querySnake.GetSqlParams(), []interface{}{"%nice%", int64(2), int64(1)}; !reflect.DeepEqual(got, want) {
		t.Fatalf("params = %#v, want %#v", got, want)
	}

}

func TestPageOr(t *testing.T) {

	var status = 2
	var pageSize int = 10
	var pageNumber int = 2

	var m = make(map[string]interface{})
	m["t2.user_id"] = 12
	if status != 0 {
		m["t2.status"] = status
	}

	var querySnake = NewQuerySnake().Select("count(1)").
		Table("table1 t1").
		LeftJoin("table2 "+" t2 on t2.id = t1.order_id").
		Where(Linker_OR, m).Order("t1.id desc").
		Limit(pageSize).
		Offset(pageSize * (pageNumber - 1)).
		BuildSql()
	if got, want := querySnake.GetSql(), "select count(1) from table1 t1 left join table2  t2 on t2.id = t1.order_id where (t2.status = ? or t2.user_id = ?) order by t1.id desc limit 10,10"; got != want {
		t.Fatalf("SQL = %q, want %q", got, want)
	}
	if got, want := querySnake.GetSqlParams(), []interface{}{int64(2), int64(12)}; !reflect.DeepEqual(got, want) {
		t.Fatalf("params = %#v, want %#v", got, want)
	}

}
func TestPage_or_And_or(t *testing.T) {

	var status = 2

	var pageSize int = 10
	var pageNumber int = 2
	var ms []map[string]interface{}
	for i := 0; i < 3; i++ {
		var m = make(map[string]interface{})
		m["t2.user_id"] = i
		if status != 0 {
			m["t2.status"] = status
		}
		ms = append(ms, m)
	}
	var querySnake = NewQuerySnake().Select("count(1)").
		Table("table1 t1").
		LeftJoin("table2 "+" t2 on t2.id = t1.order_id").
		Where(Linker_or_AND_or, ms...).Order("t1.id desc").
		Limit(pageSize).
		Offset(pageSize * (pageNumber - 1)).
		BuildSql()
	if got, want := querySnake.GetSql(), "select count(1) from table1 t1 left join table2  t2 on t2.id = t1.order_id where (t2.status = ? or t2.user_id = ?) and (t2.status = ? or t2.user_id = ?) and (t2.status = ? or t2.user_id = ?) order by t1.id desc limit 10,10"; got != want {
		t.Fatalf("SQL = %q, want %q", got, want)
	}
	if got, want := querySnake.GetSqlParams(), []interface{}{int64(2), int64(0), int64(2), int64(1), int64(2), int64(2)}; !reflect.DeepEqual(got, want) {
		t.Fatalf("params = %#v, want %#v", got, want)
	}

}

func TestPage_and_AND_or(t *testing.T) {

	var status = 2

	var pageSize int = 10
	var pageNumber int = 2
	var ms []map[string]interface{}
	for i := 0; i < 2; i++ {
		var m = make(map[string]interface{})
		m["t2.user_id"] = i
		if status != 0 {
			m["t2.status"] = status
		}
		ms = append(ms, m)
	}
	var querySnake = NewQuerySnake().Select("count(1)").
		Table("table1 t1").
		LeftJoin("table2 "+" t2 on t2.id = t1.order_id").
		Where(Linker_and_AND_or, ms...).Order("t1.id desc").
		Limit(pageSize).
		Offset(pageSize * (pageNumber - 1)).
		BuildSql()
	if got, want := querySnake.GetSql(), "select count(1) from table1 t1 left join table2  t2 on t2.id = t1.order_id where (t2.status = ? and t2.user_id = ?) and (t2.status = ? or t2.user_id = ?) order by t1.id desc limit 10,10"; got != want {
		t.Fatalf("SQL = %q, want %q", got, want)
	}
	if got, want := querySnake.GetSqlParams(), []interface{}{int64(2), int64(0), int64(2), int64(1)}; !reflect.DeepEqual(got, want) {
		t.Fatalf("params = %#v, want %#v", got, want)
	}

}
