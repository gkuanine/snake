package snake

import (
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestConcurrentIndependentBuilders(t *testing.T) {
	const workers = 64
	const iterations = 50

	var wait sync.WaitGroup
	errors := make(chan error, workers)
	for worker := 0; worker < workers; worker++ {
		wait.Add(1)
		go func(worker int) {
			defer wait.Done()
			for iteration := 0; iteration < iterations; iteration++ {
				rowID := worker*iterations + iteration
				query, err := NewQuerySnake().
					Select("d.id, e.status").
					From("device d").
					LeftJoin("event e", "e.device_id = d.id AND e.kind = ?", "telemetry").
					Where(Linker_AND, map[string]interface{}{
						"d.id":        rowID,
						"d.tenant_id": worker,
					}).
					UnionAll(NewQuerySnake().
						Select("d.id, d.status").
						From("device_archive d").
						Where(Linker_AND, map[string]interface{}{"d.tenant_id": worker})).
					Order("id desc").
					Limit(10).
					Offset(0).
					BuildSqlE()
				if err != nil {
					errors <- fmt.Errorf("worker %d iteration %d: build query: %w", worker, iteration, err)
					return
				}

				params := query.GetSqlParams()
				wantParams := []interface{}{"telemetry", int64(rowID), int64(worker), int64(worker)}
				if !reflect.DeepEqual(params, wantParams) {
					errors <- fmt.Errorf("worker %d iteration %d: params %#v, want %#v", worker, iteration, params, wantParams)
					return
				}
				if !strings.Contains(query.GetSql(), " union all ") || !strings.HasSuffix(query.GetSql(), "order by id desc limit 0,10") {
					errors <- fmt.Errorf("worker %d iteration %d: unexpected SQL %q", worker, iteration, query.GetSql())
					return
				}

				update, err := NewUpdateSnake().
					Table("device").
					Update(map[string]interface{}{"status": iteration}).
					Where(map[string]interface{}{"id": rowID}).
					BuildSqlE()
				if err != nil {
					errors <- fmt.Errorf("worker %d iteration %d: build update: %w", worker, iteration, err)
					return
				}
				if got, want := update.GetSqlParams(), []interface{}{int64(iteration), int64(rowID)}; !reflect.DeepEqual(got, want) {
					errors <- fmt.Errorf("worker %d iteration %d: update params %#v, want %#v", worker, iteration, got, want)
					return
				}

				deleteQuery, err := NewDeleteSnake().
					Table("device_log").
					Where(map[string]interface{}{"device_id": rowID}).
					MaxRows(100).
					BuildSqlE()
				if err != nil {
					errors <- fmt.Errorf("worker %d iteration %d: build delete: %w", worker, iteration, err)
					return
				}
				if got, want := deleteQuery.GetSqlParams(), []interface{}{int64(rowID)}; !reflect.DeepEqual(got, want) {
					errors <- fmt.Errorf("worker %d iteration %d: delete params %#v, want %#v", worker, iteration, got, want)
					return
				}
			}
		}(worker)
	}

	wait.Wait()
	close(errors)
	for err := range errors {
		t.Error(err)
	}
}

func TestConcurrentReadOnlyConditionMap(t *testing.T) {
	const workers = 64
	const iterations = 100
	conditions := map[string]interface{}{
		"tenant_id": int64(42),
		"status":    int64(1),
	}

	var wait sync.WaitGroup
	errors := make(chan error, workers)
	for worker := 0; worker < workers; worker++ {
		wait.Add(1)
		go func(worker int) {
			defer wait.Done()
			for iteration := 0; iteration < iterations; iteration++ {
				sqlText, params, err := BuildAndOrWhere(conditions, "and")
				if err != nil {
					errors <- fmt.Errorf("worker %d iteration %d: %w", worker, iteration, err)
					return
				}
				if sqlText != "(status = ? and tenant_id = ?)" || !reflect.DeepEqual(params, []interface{}{int64(1), int64(42)}) {
					errors <- fmt.Errorf("worker %d iteration %d: got (%q, %#v)", worker, iteration, sqlText, params)
					return
				}
			}
		}(worker)
	}

	wait.Wait()
	close(errors)
	for err := range errors {
		t.Error(err)
	}
}

func TestRepeatedBuildDoesNotAccumulateParams(t *testing.T) {
	query := NewQuerySnake().Select("id").From("device")
	for i := 0; i < 1000; i++ {
		built, err := query.
			Where(Linker_AND, map[string]interface{}{"id": i}).
			BuildSqlE()
		if err != nil {
			t.Fatalf("iteration %d: build query: %v", i, err)
		}
		if got, want := built.GetSqlParams(), []interface{}{int64(i)}; !reflect.DeepEqual(got, want) {
			t.Fatalf("iteration %d: params %#v, want %#v", i, got, want)
		}
	}

	update := NewUpdateSnake().Table("device")
	deleteQuery := NewDeleteSnake().Table("device_log").MaxRows(10)
	for i := 0; i < 1000; i++ {
		builtUpdate, err := update.
			Update(map[string]interface{}{"status": i}).
			Where(map[string]interface{}{"id": i}).
			BuildSqlE()
		if err != nil {
			t.Fatalf("update iteration %d: build statement: %v", i, err)
		}
		if got, want := builtUpdate.GetSqlParams(), []interface{}{int64(i), int64(i)}; !reflect.DeepEqual(got, want) {
			t.Fatalf("update iteration %d: params %#v, want %#v", i, got, want)
		}

		builtDelete, err := deleteQuery.
			Where(map[string]interface{}{"id": i}).
			BuildSqlE()
		if err != nil {
			t.Fatalf("delete iteration %d: build statement: %v", i, err)
		}
		if got, want := builtDelete.GetSqlParams(), []interface{}{int64(i)}; !reflect.DeepEqual(got, want) {
			t.Fatalf("delete iteration %d: params %#v, want %#v", i, got, want)
		}
	}
}

func TestByteParametersDoNotAliasBuilderState(t *testing.T) {
	original := []byte("abc")
	query, err := NewQuerySnake().
		Select("id").
		From("device").
		Where(Linker_AND, map[string]interface{}{"payload": original}).
		BuildSqlE()
	if err != nil {
		t.Fatalf("build query: %v", err)
	}

	original[0] = 'x'
	firstRead := query.GetSqlParams()
	if got, want := string(firstRead[0].([]byte)), "abc"; got != want {
		t.Fatalf("parameter after input mutation = %q, want %q", got, want)
	}
	firstRead[0].([]byte)[1] = 'y'
	secondRead := query.GetSqlParams()
	if got, want := string(secondRead[0].([]byte)), "abc"; got != want {
		t.Fatalf("parameter after getter mutation = %q, want %q", got, want)
	}

	joinBytes := []byte("xyz")
	joinQuery, err := NewQuerySnake().
		Select("d.id").
		From("device d").
		LeftJoin("event e", "e.device_id = d.id AND e.payload = ?", joinBytes).
		BuildSqlE()
	if err != nil {
		t.Fatalf("build join query: %v", err)
	}
	joinBytes[0] = 'q'
	if got, want := string(joinQuery.GetSqlParams()[0].([]byte)), "xyz"; got != want {
		t.Fatalf("JOIN parameter after input mutation = %q, want %q", got, want)
	}
}

func TestCyclicUnionReturnsBuildError(t *testing.T) {
	query := NewQuerySnake().Select("id").From("device")
	query.UnionAll(query)
	if _, err := query.BuildSqlE(); err == nil {
		t.Fatal("expected a build error for a cyclic UNION")
	}
}

func BenchmarkBuildSqlE(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, err := NewQuerySnake().
			Select("id, name").
			From("device").
			Where(Linker_AND, map[string]interface{}{"status": i, "tenant_id": 42}).
			BuildSqlE()
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkBuildUnionAll(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_, err := NewQuerySnake().
			Select("id, name").
			From("device").
			Where(Linker_AND, map[string]interface{}{"status": i}).
			UnionAll(NewQuerySnake().
				Select("id, name").
				From("device_archive").
				Where(Linker_AND, map[string]interface{}{"status": i})).
			Order("id desc").
			Limit(20).
			Offset(0).
			BuildSqlE()
		if err != nil {
			b.Fatal(err)
		}
	}
}
