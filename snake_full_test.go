package snake

import (
	"math"
	"reflect"
	"strings"
	"testing"
)

func requireBuildError(t *testing.T, err error, contains string) {
	t.Helper()
	if err == nil {
		t.Fatal("expected a build error")
	}
	if contains != "" && !strings.Contains(err.Error(), contains) {
		t.Fatalf("error %q does not contain %q", err, contains)
	}
}

func requirePanic(t *testing.T, call func()) {
	t.Helper()
	deferred := false
	func() {
		defer func() { deferred = recover() != nil }()
		call()
	}()
	if !deferred {
		t.Fatal("expected a panic")
	}
}

func TestBuildAndOrWhereOperatorsAndStableParameterOrder(t *testing.T) {
	where := map[string]interface{}{
		"z >=":   9,
		"a":      1,
		"m like": "%sensor%",
		"b in":   []int{2, 3},
		"c !=":   4,
		"d <>":   5,
		"e >":    6,
		"f <":    7,
		"g <=":   8,
	}
	sqlText, params, err := BuildAndOrWhere(where, " AND ")
	if err != nil {
		t.Fatalf("BuildAndOrWhere: %v", err)
	}
	wantSQL := "(a = ? and b IN (?, ?) and c != ? and d <> ? and e > ? and f < ? and g <= ? and m like ? and z >= ?)"
	if sqlText != wantSQL {
		t.Fatalf("SQL = %q, want %q", sqlText, wantSQL)
	}
	wantParams := []interface{}{int64(1), int64(2), int64(3), int64(4), int64(5), int64(6), int64(7), int64(8), "%sensor%", int64(9)}
	if !reflect.DeepEqual(params, wantParams) {
		t.Fatalf("params = %#v, want %#v", params, wantParams)
	}

	// Map iteration order must not change either SQL or argument order.
	for i := 0; i < 20; i++ {
		repeatedSQL, repeatedParams, err := BuildAndOrWhere(where, "and")
		if err != nil {
			t.Fatalf("repeat %d: %v", i, err)
		}
		if repeatedSQL != wantSQL || !reflect.DeepEqual(repeatedParams, wantParams) {
			t.Fatalf("repeat %d changed output: %q %#v", i, repeatedSQL, repeatedParams)
		}
	}
}

func TestBuildAndOrWhereNullAndEmptyIn(t *testing.T) {
	sqlText, params, err := BuildAndOrWhere(map[string]interface{}{
		"deleted_at":  IsNull,
		"archived_at": IsNotNull,
		"id in":       []int{},
	}, "or")
	if err != nil {
		t.Fatalf("BuildAndOrWhere: %v", err)
	}
	if want := "(archived_at IS NOT NULL or deleted_at IS NULL or id IN (NULL))"; sqlText != want {
		t.Fatalf("SQL = %q, want %q", sqlText, want)
	}
	if params != nil {
		t.Fatalf("params = %#v, want nil", params)
	}
}

func TestBuildAndOrWhereINShapes(t *testing.T) {
	tests := []struct {
		name  string
		value interface{}
		sql   string
		args  []interface{}
	}{
		{name: "scalar", value: 8, sql: "(id IN (?))", args: []interface{}{int64(8)}},
		{name: "array", value: [2]int{8, 9}, sql: "(id IN (?, ?))", args: []interface{}{int64(8), int64(9)}},
		{name: "bytes are scalar", value: []byte("ab"), sql: "(id IN (?))", args: []interface{}{[]byte("ab")}},
		{name: "empty typed slice", value: []string{}, sql: "(id IN (NULL))", args: nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			gotSQL, gotArgs, err := BuildAndOrWhere(map[string]interface{}{"id in": test.value}, "and")
			if err != nil {
				t.Fatalf("BuildAndOrWhere: %v", err)
			}
			if gotSQL != test.sql || !reflect.DeepEqual(gotArgs, test.args) {
				t.Fatalf("got (%q, %#v), want (%q, %#v)", gotSQL, gotArgs, test.sql, test.args)
			}
		})
	}
}

func TestBuildAndOrWhereRejectsInvalidInputs(t *testing.T) {
	tests := []struct {
		name   string
		where  map[string]interface{}
		linker string
		want   string
	}{
		{name: "empty map", where: map[string]interface{}{}, linker: "and", want: "cannot be empty"},
		{name: "invalid linker", where: map[string]interface{}{"id": 1}, linker: "xor", want: "unsupported where linker"},
		{name: "blank key", where: map[string]interface{}{"   ": 1}, linker: "and", want: "invalid query condition"},
		{name: "too many key parts", where: map[string]interface{}{"created at desc": 1}, linker: "and", want: "invalid query condition"},
		{name: "unsupported operator", where: map[string]interface{}{"id between": []int{1, 2}}, linker: "and", want: "unsupported operator"},
		{name: "null with operator", where: map[string]interface{}{"deleted_at =": IsNull}, linker: "and", want: "column-only condition"},
		{name: "invalid null marker", where: map[string]interface{}{"deleted_at": NullType(99)}, linker: "and", want: "invalid null condition"},
		{name: "nil IN", where: map[string]interface{}{"id in": nil}, linker: "and", want: "value cannot be nil"},
		{name: "unsupported scalar IN value", where: map[string]interface{}{"id in": make(chan int)}, linker: "and", want: "invalid IN condition"},
		{name: "unsupported driver value", where: map[string]interface{}{"id": make(chan int)}, linker: "and", want: "invalid value"},
		{name: "unsupported IN element", where: map[string]interface{}{"id in": []interface{}{1, make(chan int)}}, linker: "and", want: "invalid IN condition"},
		{name: "empty raw value", where: map[string]interface{}{"id": UnsafeSQL("  ")}, linker: "and", want: "raw SQL expression"},
		{name: "empty raw IN expression", where: map[string]interface{}{"id in": UnsafeSQL(" ")}, linker: "and", want: "raw SQL expression cannot be empty"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, _, err := BuildAndOrWhere(test.where, test.linker)
			requireBuildError(t, err, test.want)
		})
	}
}

func TestUnsafeSQLIsExplicitAndOrdinaryValuesStayBound(t *testing.T) {
	const payload = "' OR 1=1 --"
	query, err := NewQuerySnake().
		Select("id").
		From("device").
		Where(Linker_AND, map[string]interface{}{"name": payload}).
		BuildSqlE()
	if err != nil {
		t.Fatalf("build parameterized query: %v", err)
	}
	if strings.Contains(query.GetSql(), payload) {
		t.Fatalf("untrusted value appeared in SQL: %q", query.GetSql())
	}
	if got, want := query.GetSqlParams(), []interface{}{payload}; !reflect.DeepEqual(got, want) {
		t.Fatalf("params = %#v, want %#v", got, want)
	}

	update, err := NewUpdateSnake().Table("device").Update(map[string]interface{}{"name": payload}).Where(map[string]interface{}{"id": 1}).BuildSqlE()
	if err != nil {
		t.Fatalf("build parameterized update: %v", err)
	}
	if strings.Contains(update.GetSql(), payload) {
		t.Fatalf("untrusted update value appeared in SQL: %q", update.GetSql())
	}
	if want := []interface{}{payload, int64(1)}; !reflect.DeepEqual(update.GetSqlParams(), want) {
		t.Fatalf("update params = %#v, want %#v", update.GetSqlParams(), want)
	}

	deleteQuery, err := NewDeleteSnake().Table("device").Where(map[string]interface{}{"name": payload}).BuildSqlE()
	if err != nil {
		t.Fatalf("build parameterized delete: %v", err)
	}
	if strings.Contains(deleteQuery.GetSql(), payload) {
		t.Fatalf("untrusted delete value appeared in SQL: %q", deleteQuery.GetSql())
	}
	if want := []interface{}{payload}; !reflect.DeepEqual(deleteQuery.GetSqlParams(), want) {
		t.Fatalf("delete params = %#v, want %#v", deleteQuery.GetSqlParams(), want)
	}
	rawDelete, err := NewDeleteSnake().Table("device").Where(map[string]interface{}{"id in": UnsafeSQL("(SELECT id FROM expired_device)")}).BuildSqlE()
	if err != nil {
		t.Fatalf("build explicitly raw delete: %v", err)
	}
	if want := "delete from device where (id IN (SELECT id FROM expired_device))"; rawDelete.GetSql() != want {
		t.Fatalf("raw delete SQL = %q, want %q", rawDelete.GetSql(), want)
	}
	if got := rawDelete.GetSqlParams(); len(got) != 0 {
		t.Fatalf("raw delete params = %#v, want none", got)
	}

	joinQuery, err := NewQuerySnake().Select("d.id").From("device d").LeftJoin("event e", "e.device_id = d.id AND e.note = ?", payload).BuildSqlE()
	if err != nil {
		t.Fatalf("build parameterized join: %v", err)
	}
	if strings.Contains(joinQuery.GetSql(), payload) {
		t.Fatalf("untrusted join value appeared in SQL: %q", joinQuery.GetSql())
	}
	if want := []interface{}{payload}; !reflect.DeepEqual(joinQuery.GetSqlParams(), want) {
		t.Fatalf("join params = %#v, want %#v", joinQuery.GetSqlParams(), want)
	}

	query, err = NewQuerySnake().
		Select("id").
		From("device").
		Where(Linker_AND, map[string]interface{}{"updated_at >": UnsafeSQL("CURRENT_TIMESTAMP - INTERVAL 1 DAY")}).
		BuildSqlE()
	if err != nil {
		t.Fatalf("build explicitly raw query: %v", err)
	}
	if want := "select id from device where (updated_at > CURRENT_TIMESTAMP - INTERVAL 1 DAY)"; query.GetSql() != want {
		t.Fatalf("SQL = %q, want %q", query.GetSql(), want)
	}
	if got := query.GetSqlParams(); len(got) != 0 {
		t.Fatalf("raw expression params = %#v, want none", got)
	}

	query, err = NewQuerySnake().
		Select("id").
		From("device").
		Where(Linker_AND, map[string]interface{}{"id in": UnsafeSQL("(SELECT device_id FROM event)")}).
		BuildSqlE()
	if err != nil {
		t.Fatalf("build raw IN query: %v", err)
	}
	if want := "select id from device where (id IN (SELECT device_id FROM event))"; query.GetSql() != want {
		t.Fatalf("raw IN SQL = %q, want %q", query.GetSql(), want)
	}
}

func TestBuildUpdateFieldValuesAndValidation(t *testing.T) {
	fieldSQL, params, err := BuildUpdateField(map[string]interface{}{
		"updated_at": UnsafeSQL("CURRENT_TIMESTAMP"),
		"name":       "sensor",
		"deleted_at": IsNull,
		"status":     2,
	})
	if err != nil {
		t.Fatalf("BuildUpdateField: %v", err)
	}
	if want := "deleted_at = NULL, name = ?, status = ?, updated_at = CURRENT_TIMESTAMP"; fieldSQL != want {
		t.Fatalf("field SQL = %q, want %q", fieldSQL, want)
	}
	if want := []interface{}{"sensor", int64(2)}; !reflect.DeepEqual(params, want) {
		t.Fatalf("params = %#v, want %#v", params, want)
	}

	tests := []struct {
		name  string
		field map[string]interface{}
		want  string
	}{
		{name: "empty map", field: map[string]interface{}{}, want: "cannot be empty"},
		{name: "blank field", field: map[string]interface{}{" ": 1}, want: "field name cannot be empty"},
		{name: "invalid null marker", field: map[string]interface{}{"deleted_at": IsNotNull}, want: "unsupported NULL"},
		{name: "unsupported value", field: map[string]interface{}{"payload": make(chan int)}, want: "invalid update value"},
		{name: "empty raw expression", field: map[string]interface{}{"updated_at": UnsafeSQL("")}, want: "raw SQL expression"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, _, err := BuildUpdateField(test.field)
			requireBuildError(t, err, test.want)
		})
	}
}

func TestQueryWhereModesAndParameterGrouping(t *testing.T) {
	tests := []struct {
		name   string
		typeID WhereType
		maps   []map[string]interface{}
		where  string
		params []interface{}
	}{
		{
			name: "AND", typeID: Linker_AND,
			maps:  []map[string]interface{}{{"b": 2, "a": 1}},
			where: " where (a = ? and b = ?)", params: []interface{}{int64(1), int64(2)},
		},
		{
			name: "OR", typeID: Linker_OR,
			maps:  []map[string]interface{}{{"b": 2, "a": 1}},
			where: " where (a = ? or b = ?)", params: []interface{}{int64(1), int64(2)},
		},
		{
			name: "OR groups joined by AND", typeID: Linker_or_AND_or,
			maps:  []map[string]interface{}{{"b": 2, "a": 1}, {"c": 3}},
			where: " where (a = ? or b = ?) and (c = ?)", params: []interface{}{int64(1), int64(2), int64(3)},
		},
		{
			name: "AND group and OR group", typeID: Linker_and_AND_or,
			maps:  []map[string]interface{}{{"b": 2, "a": 1}, {"d": 4, "c": 3}},
			where: " where (a = ? and b = ?) and (c = ? or d = ?)", params: []interface{}{int64(1), int64(2), int64(3), int64(4)},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			query, err := NewQuerySnake().Select("id").From("device").Where(test.typeID, test.maps...).BuildSqlE()
			if err != nil {
				t.Fatalf("BuildSqlE: %v", err)
			}
			if want := "select id from device" + test.where; query.GetSql() != want {
				t.Fatalf("SQL = %q, want %q", query.GetSql(), want)
			}
			if !reflect.DeepEqual(query.GetSqlParams(), test.params) {
				t.Fatalf("params = %#v, want %#v", query.GetSqlParams(), test.params)
			}
		})
	}
}

func TestQueryWhereModeErrors(t *testing.T) {
	tests := []struct {
		name   string
		typeID WhereType
		maps   []map[string]interface{}
		want   string
	}{
		{name: "unknown type", typeID: WhereType(99), maps: []map[string]interface{}{{"id": 1}}, want: "unsupported where linker"},
		{name: "AND requires one map", typeID: Linker_AND, maps: []map[string]interface{}{{"id": 1}, {"x": 2}}, want: "exactly one map"},
		{name: "OR requires one map", typeID: Linker_OR, maps: []map[string]interface{}{{"id": 1}, {"x": 2}}, want: "exactly one map"},
		{name: "complex requires two maps", typeID: Linker_or_AND_or, maps: []map[string]interface{}{{"id": 1}}, want: "at least two maps"},
		{name: "mixed requires two maps", typeID: Linker_and_AND_or, maps: []map[string]interface{}{{"id": 1}}, want: "exactly two maps"},
		{name: "empty group", typeID: Linker_or_AND_or, maps: []map[string]interface{}{{"id": 1}, {}}, want: "cannot be empty"},
		{name: "empty second mixed group", typeID: Linker_and_AND_or, maps: []map[string]interface{}{{"id": 1}, {}}, want: "cannot be empty"},
		{name: "empty first mixed group", typeID: Linker_and_AND_or, maps: []map[string]interface{}{{}, {"id": 1}}, want: "cannot be empty"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := NewQuerySnake().Select("id").From("device").Where(test.typeID, test.maps...).BuildSqlE()
			requireBuildError(t, err, test.want)
		})
	}
}

func TestQueryClauseCompositionAndNoWhere(t *testing.T) {
	query, err := NewQuerySnake().
		Field("d.id", "count(e.id)").
		Table("device d").
		LeftJoin("event e ON e.device_id = d.id").
		GroupBy("d.id").
		Having("count(e.id) > 0", "count(e.id) < 10").
		Order("d.id DESC", "d.name ASC").
		Limit(10).
		Offset(20).
		BuildSqlE()
	if err != nil {
		t.Fatalf("BuildSqlE: %v", err)
	}
	want := "select d.id, count(e.id) from device d left join event e ON e.device_id = d.id group by d.id having count(e.id) > 0 AND count(e.id) < 10 order by d.id DESC, d.name ASC limit 20,10"
	if query.GetSql() != want {
		t.Fatalf("SQL = %q, want %q", query.GetSql(), want)
	}
	if len(query.GetSqlParams()) != 0 {
		t.Fatalf("params = %#v, want none", query.GetSqlParams())
	}
}

func TestQueryBuildValidationAndStateInvalidation(t *testing.T) {
	tests := []struct {
		name  string
		query *QuerySnake
		want  string
	}{
		{name: "empty fields", query: NewQuerySnake().From("device"), want: "select fields cannot be empty"},
		{name: "empty table", query: NewQuerySnake().Select("id"), want: "table cannot be empty"},
		{name: "invalid limit", query: NewQuerySnake().Select("id").From("device").Limit(1.5), want: "invalid limit"},
		{name: "nil offset", query: NewQuerySnake().Select("id").From("device").Offset(nil), want: "invalid offset"},
		{name: "limit overflow", query: NewQuerySnake().Select("id").From("device").Limit(uint64(math.MaxUint64)), want: "overflows int64"},
		{name: "blank join", query: NewQuerySnake().Select("id").From("device").LeftJoin(" "), want: "left join cannot be empty"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := test.query.BuildSqlE()
			requireBuildError(t, err, test.want)
		})
	}

	query, err := NewQuerySnake().Select("id").From("device").BuildSqlE()
	if err != nil {
		t.Fatalf("initial build: %v", err)
	}
	_, err = query.Select(" ").BuildSqlE()
	requireBuildError(t, err, "select fields cannot be empty")
	requirePanic(t, func() { query.GetSql() })
	requirePanic(t, func() { query.GetSqlParams() })
}

func TestPaginationIntegerTypesAndNormalization(t *testing.T) {
	tests := []struct {
		name   string
		limit  interface{}
		offset interface{}
		want   string
	}{
		{name: "integer aliases", limit: int32(10), offset: uint16(3), want: " limit 3,10"},
		{name: "negative offset normalized", limit: int64(5), offset: -3, want: " limit 0,5"},
		{name: "negative limit omitted", limit: -2, offset: 4, want: ""},
		{name: "zero limit omitted", limit: 0, offset: 4, want: ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			query, err := NewQuerySnake().Select("id").From("device").Limit(test.limit).Offset(test.offset).BuildSqlE()
			if err != nil {
				t.Fatalf("BuildSqlE: %v", err)
			}
			if !strings.HasSuffix(query.GetSql(), test.want) {
				t.Fatalf("SQL = %q, expected suffix %q", query.GetSql(), test.want)
			}
		})
	}

	query, err := NewQuerySnake().Select("id").From("device").Limit("bad").Limit(4).BuildSqlE()
	if err != nil || !strings.HasSuffix(query.GetSql(), " limit 0,4") {
		t.Fatalf("valid Limit should replace prior invalid input; query=%v err=%v", query, err)
	}
}

func TestLeftJoinArgumentModesAndOnWhere(t *testing.T) {
	query, err := NewQuerySnake().Select("d.id").From("device d").
		LeftJoin("event e", "e.device_id = d.id AND e.kind = ?", "telemetry").
		LeftJoinOnWhere("alarm a", "a.device_id = d.id AND a.created_at > ?", map[string]interface{}{"a.status": 1}, "2026-01-01").
		Where(Linker_AND, map[string]interface{}{"d.tenant_id": 7}).BuildSqlE()
	if err != nil {
		t.Fatalf("BuildSqlE: %v", err)
	}
	wantSQL := "select d.id from device d left join event e on e.device_id = d.id AND e.kind = ? left join alarm a on (a.device_id = d.id AND a.created_at > ?) and (a.status = ?) where (d.tenant_id = ?)"
	if query.GetSql() != wantSQL {
		t.Fatalf("SQL = %q, want %q", query.GetSql(), wantSQL)
	}
	wantParams := []interface{}{"telemetry", "2026-01-01", int64(1), int64(7)}
	if !reflect.DeepEqual(query.GetSqlParams(), wantParams) {
		t.Fatalf("params = %#v, want %#v", query.GetSqlParams(), wantParams)
	}

	legacy, err := NewQuerySnake().Select("d.id").From("device d").LeftJoin("event e", "e.device_id = d.id").BuildSqlE()
	if err != nil || !strings.Contains(legacy.GetSql(), "left join event e on e.device_id = d.id") {
		t.Fatalf("legacy join failed: query=%v err=%v", legacy, err)
	}
	fragments, err := NewQuerySnake().Select("d.id").From("device d").LeftJoin("event e ON e.device_id = d.id", "extra e2 ON e2.id = e.id").BuildSqlE()
	if err != nil || !strings.Contains(fragments.GetSql(), "left join event e ON") || !strings.Contains(fragments.GetSql(), "left join extra e2 ON") {
		t.Fatalf("fragment joins failed: query=%v err=%v", fragments, err)
	}
	cleared, err := NewQuerySnake().Select("d.id").From("device d").LeftJoin("event e", "e.device_id = d.id").LeftJoin().BuildSqlE()
	if err != nil || strings.Contains(cleared.GetSql(), "left join") {
		t.Fatalf("empty LeftJoin should clear prior joins: query=%v err=%v", cleared, err)
	}
}

func TestLeftJoinRejectsInvalidCalls(t *testing.T) {
	tests := []struct {
		name string
		join []interface{}
		want string
	}{
		{name: "non-string fragment", join: []interface{}{"event e", 1}, want: "带参数的 LeftJoin"},
		{name: "invalid parameterized condition", join: []interface{}{"event e", "e.id = d.id", 1}, want: "带参数的 LeftJoin"},
		{name: "empty on condition", join: []interface{}{"event e", " ", 1}, want: "带参数的 LeftJoin"},
		{name: "empty table in legacy form", join: []interface{}{" ", "e.device_id = d.id"}, want: "table cannot be empty"},
		{name: "empty table in parameterized form", join: []interface{}{" ", "e.device_id = ?", 1}, want: "table cannot be empty"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			builder := NewQuerySnake().Select("id").From("device").LeftJoin(test.join...)
			_, err := builder.BuildSqlE()
			requireBuildError(t, err, test.want)
		})
	}

	_, err := NewQuerySnake().Select("id").From("device").LeftJoinOnWhere(" ", "id = device_id", nil).BuildSqlE()
	requireBuildError(t, err, "cannot be empty")
	_, err = NewQuerySnake().Select("id").From("device").LeftJoinOnWhere("event e", "e.id = d.event_id", map[string]interface{}{"id between": 1}).BuildSqlE()
	requireBuildError(t, err, "unsupported operator")

	withoutExtraOnFilters, err := NewQuerySnake().Select("id").From("device").LeftJoinOnWhere("event e", "e.device_id = d.id", nil).BuildSqlE()
	if err != nil || withoutExtraOnFilters.GetSql() != "select id from device left join event e on (e.device_id = d.id)" {
		t.Fatalf("LEFT JOIN without extra conditions: query=%v err=%v", withoutExtraOnFilters, err)
	}
}

func TestUnionParametersMultipleBranchesAndErrors(t *testing.T) {
	query, err := NewQuerySnake().Select("id").From("active_device").Where(Linker_AND, map[string]interface{}{"status": 1}).
		Union(NewQuerySnake().Select("id").From("paused_device").Where(Linker_AND, map[string]interface{}{"status": 2})).
		UnionAll(NewQuerySnake().Select("id").From("archived_device").Where(Linker_AND, map[string]interface{}{"status": 3})).
		Order("id").Limit(20).BuildSqlE()
	if err != nil {
		t.Fatalf("BuildSqlE: %v", err)
	}
	wantSQL := "(select id from active_device where (status = ?)) union (select id from paused_device where (status = ?)) union all (select id from archived_device where (status = ?)) order by id limit 0,20"
	if query.GetSql() != wantSQL {
		t.Fatalf("SQL = %q, want %q", query.GetSql(), wantSQL)
	}
	if want := []interface{}{int64(1), int64(2), int64(3)}; !reflect.DeepEqual(query.GetSqlParams(), want) {
		t.Fatalf("params = %#v, want %#v", query.GetSqlParams(), want)
	}

	_, err = NewQuerySnake().Select("id").From("device").Union(nil).BuildSqlE()
	requireBuildError(t, err, "不能为 nil")

	first := NewQuerySnake().Select("id").From("first")
	second := NewQuerySnake().Select("id").From("second")
	first.UnionAll(second)
	second.Union(first)
	_, err = first.BuildSqlE()
	requireBuildError(t, err, "循环引用")

	malformed := NewQuerySnake().Select("id").From("root")
	malformed.unions = []unionClause{{query: nil}}
	_, err = malformed.BuildSqlE()
	requireBuildError(t, err, "分支不能为 nil")

	shared := NewQuerySnake().Select("id").From("shared")
	query, err = NewQuerySnake().Select("id").From("root").Union(shared).UnionAll(shared).BuildSqlE()
	if err != nil {
		t.Fatalf("reusing a non-cyclic branch: %v", err)
	}
	if got := strings.Count(query.GetSql(), "select id from shared"); got != 2 {
		t.Fatalf("shared branch count = %d, want 2", got)
	}
}

func TestUpdateBuildValidationAndParameterOrder(t *testing.T) {
	update, err := NewUpdateSnake().Table("device").
		Update(map[string]interface{}{"status": 2, "updated_at": UnsafeSQL("CURRENT_TIMESTAMP"), "name": "new"}).
		Where(map[string]interface{}{"tenant_id": 7, "id": 11}).BuildSqlE()
	if err != nil {
		t.Fatalf("BuildSqlE: %v", err)
	}
	if want := "update device set name = ?, status = ?, updated_at = CURRENT_TIMESTAMP where (id = ? and tenant_id = ?)"; update.GetSql() != want {
		t.Fatalf("SQL = %q, want %q", update.GetSql(), want)
	}
	if want := []interface{}{"new", int64(2), int64(11), int64(7)}; !reflect.DeepEqual(update.GetSqlParams(), want) {
		t.Fatalf("params = %#v, want %#v", update.GetSqlParams(), want)
	}

	tests := []struct {
		name    string
		builder *UpdateSnake
		want    string
	}{
		{name: "empty table", builder: NewUpdateSnake().Update(map[string]interface{}{"name": "x"}).Where(map[string]interface{}{"id": 1}), want: "table cannot be empty"},
		{name: "empty fields", builder: NewUpdateSnake().Table("device").Update(nil).Where(map[string]interface{}{"id": 1}), want: "update fields cannot be empty"},
		{name: "missing where", builder: NewUpdateSnake().Table("device").Update(map[string]interface{}{"name": "x"}), want: "requires at least one WHERE"},
		{name: "empty where", builder: NewUpdateSnake().Table("device").Update(map[string]interface{}{"name": "x"}).Where(map[string]interface{}{}), want: "requires at least one WHERE"},
		{name: "invalid where", builder: NewUpdateSnake().Table("device").Update(map[string]interface{}{"name": "x"}).Where(map[string]interface{}{"id between": 1}), want: "unsupported operator"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := test.builder.BuildSqlE()
			requireBuildError(t, err, test.want)
		})
	}
}

func TestDeleteSafetyAndMaxRows(t *testing.T) {
	tests := []struct {
		name    string
		builder *DeleteSnake
		want    string
	}{
		{name: "missing table", builder: NewDeleteSnake().Where(map[string]interface{}{"id": 1}), want: "table cannot be empty"},
		{name: "missing where", builder: NewDeleteSnake().Table("device"), want: "requires a WHERE"},
		{name: "full table requires max rows", builder: NewDeleteSnake().Table("device").AllowAllRows(), want: "requires MaxRows"},
		{name: "zero max rows", builder: NewDeleteSnake().Table("device").AllowAllRows().MaxRows(0), want: "greater than zero"},
		{name: "negative max rows", builder: NewDeleteSnake().Table("device").AllowAllRows().MaxRows(-1), want: "greater than zero"},
		{name: "fractional max rows", builder: NewDeleteSnake().Table("device").Where(map[string]interface{}{"id": 1}).MaxRows(1.2), want: "must be an integer"},
		{name: "overflow max rows", builder: NewDeleteSnake().Table("device").Where(map[string]interface{}{"id": 1}).MaxRows(uint64(math.MaxUint64)), want: "overflows int64"},
		{name: "invalid where", builder: NewDeleteSnake().Table("device").Where(map[string]interface{}{"id between": 1}), want: "unsupported operator"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := test.builder.BuildSqlE()
			requireBuildError(t, err, test.want)
		})
	}

	query, err := NewDeleteSnake().Table("device_log").Where(map[string]interface{}{"device_id": 12}).MaxRows(uint16(100)).BuildSqlE()
	if err != nil {
		t.Fatalf("conditional delete: %v", err)
	}
	if want := "delete from device_log where (device_id = ?) limit 100"; query.GetSql() != want {
		t.Fatalf("SQL = %q, want %q", query.GetSql(), want)
	}
	if want := []interface{}{int64(12)}; !reflect.DeepEqual(query.GetSqlParams(), want) {
		t.Fatalf("params = %#v, want %#v", query.GetSqlParams(), want)
	}

	query, err = NewDeleteSnake().Table("device_log").AllowAllRows().MaxRows(5).BuildSqlE()
	if err != nil || query.GetSql() != "delete from device_log limit 5" {
		t.Fatalf("bounded full-table delete: query=%v err=%v", query, err)
	}
	if got := query.GetSqlParams(); len(got) != 0 {
		t.Fatalf("params = %#v, want none", got)
	}

	query, err = NewDeleteSnake().Table("device_log").MaxRows(10).MaxRows(4).Where(map[string]interface{}{"id": 3}).BuildSqlE()
	if err != nil || !strings.HasSuffix(query.GetSql(), "limit 4") {
		t.Fatalf("latest valid MaxRows should win: query=%v err=%v", query, err)
	}
}

func TestGettersRequireSuccessfulBuild(t *testing.T) {
	requirePanic(t, func() { NewQuerySnake().GetSql() })
	requirePanic(t, func() { NewQuerySnake().GetSqlParams() })
	requirePanic(t, func() { NewUpdateSnake().GetSql() })
	requirePanic(t, func() { NewUpdateSnake().GetSqlParams() })
	requirePanic(t, func() { NewDeleteSnake().GetSql() })
	requirePanic(t, func() { NewDeleteSnake().GetSqlParams() })
	requirePanic(t, func() { NewQuerySnake().BuildSql() })
	requirePanic(t, func() { NewUpdateSnake().BuildSql() })
	requirePanic(t, func() { NewDeleteSnake().BuildSql() })

	query := NewQuerySnake().Select("id").From("device")
	_, err := query.BuildSqlE()
	if err != nil {
		t.Fatalf("BuildSqlE: %v", err)
	}
	if got, want := query.GetSqlParams(), []interface{}(nil); !reflect.DeepEqual(got, want) {
		t.Fatalf("empty params = %#v, want nil", got)
	}
}
