package snake

import (
	"fmt"
	"reflect"
	"strings"
)

type NullType byte
type WhereType byte

const (
	_ NullType = iota
	// IsNull the same as `is null`
	IsNull
	// IsNotNull the same as `is not null`
	IsNotNull

	Linker_AND WhereType = iota
	Linker_OR
	Linker_or_AND_or
	Linker_and_AND_or
)

type QuerySnake struct {
	field       string
	table       string
	leftJoin    []joinClause
	leftJoinErr error
	where       []map[string]interface{}
	whereType   WhereType
	groupBy     []string
	having      []string
	order       []string
	limit       int64
	offset      int64
	lastSql     string
	lastParams  []interface{}
	isBuild     bool
	limitErr    error
	offsetErr   error
}

type joinClause struct {
	sql    string
	params []interface{}
}

func NewQuerySnake() *QuerySnake {
	return &QuerySnake{}
}

func (p *QuerySnake) Select(fields ...string) *QuerySnake {
	p.field = strings.Join(fields, ", ")
	return p
}

// Field is kept as an alias for callers using the name from older examples.
func (p *QuerySnake) Field(fields ...string) *QuerySnake {
	return p.Select(fields...)
}

func (p *QuerySnake) Table(table string) *QuerySnake {
	p.table = table
	return p
}

// LeftJoin accepts complete join fragments, or a table and ON condition pair.
func (p *QuerySnake) LeftJoin(leftJoin ...string) *QuerySnake {
	if len(leftJoin) == 2 && looksLikeJoinCondition(leftJoin[1]) {
		p.leftJoin = []joinClause{{sql: strings.TrimSpace(leftJoin[0]) + " on " + strings.TrimSpace(leftJoin[1])}}
		return p
	}
	p.leftJoin = make([]joinClause, 0, len(leftJoin))
	for _, join := range leftJoin {
		p.leftJoin = append(p.leftJoin, joinClause{sql: join})
	}
	return p
}

// LeftJoinOn adds a LEFT JOIN using an explicit table, ON condition, and
// optional bound arguments for placeholders in the ON condition.
func (p *QuerySnake) LeftJoinOn(table, condition string, args ...interface{}) *QuerySnake {
	if strings.TrimSpace(table) == "" || strings.TrimSpace(condition) == "" {
		p.leftJoinErr = fmt.Errorf("left join table and ON condition cannot be empty")
		return p
	}
	p.leftJoin = append(p.leftJoin, joinClause{
		sql:    strings.TrimSpace(table) + " on " + strings.TrimSpace(condition),
		params: append([]interface{}(nil), args...),
	})
	return p
}

// LeftJoinOnWhere adds AND conditions to the JOIN's ON clause, preserving
// unmatched rows from the left table. onArgs bind placeholders in onCondition.
func (p *QuerySnake) LeftJoinOnWhere(table, onCondition string, conditions map[string]interface{}, onArgs ...interface{}) *QuerySnake {
	if strings.TrimSpace(table) == "" || strings.TrimSpace(onCondition) == "" {
		p.leftJoinErr = fmt.Errorf("left join table and ON condition cannot be empty")
		return p
	}

	joinSQL := strings.TrimSpace(table) + " on (" + strings.TrimSpace(onCondition) + ")"
	args := append([]interface{}(nil), onArgs...)
	if len(conditions) > 0 {
		conditionSQL, conditionArgs, err := BuildAndOrWhere(conditions, "and")
		if err != nil {
			p.leftJoinErr = err
			return p
		}
		joinSQL += " and " + conditionSQL
		args = append(args, conditionArgs...)
	}

	p.leftJoin = append(p.leftJoin, joinClause{sql: joinSQL, params: args})
	return p
}

func looksLikeJoinCondition(value string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	return strings.Contains(value, "=") && !strings.Contains(value, " on ") &&
		!strings.Contains(value, " join ")
}

func (p *QuerySnake) Where(whereType WhereType, where ...map[string]interface{}) *QuerySnake {
	p.where = where
	p.whereType = whereType
	return p
}

func (p *QuerySnake) GroupBy(groupBy ...string) *QuerySnake {
	p.groupBy = append([]string(nil), groupBy...)
	return p
}

func (p *QuerySnake) Having(having ...string) *QuerySnake {
	p.having = append([]string(nil), having...)
	return p
}

func (p *QuerySnake) Order(order ...string) *QuerySnake {
	p.order = append([]string(nil), order...)
	return p
}

// Limit accepts int and int64 values so code using earlier releases can upgrade
// without changing its pagination variables.
func (p *QuerySnake) Limit(limit interface{}) *QuerySnake {
	p.limit, p.limitErr = integerValue(limit)
	return p
}

// Offset accepts int and int64 values so code using earlier releases can upgrade
// without changing its pagination variables.
func (p *QuerySnake) Offset(offset interface{}) *QuerySnake {
	p.offset, p.offsetErr = integerValue(offset)
	return p
}

func integerValue(value interface{}) (int64, error) {
	reflected := reflect.ValueOf(value)
	if !reflected.IsValid() {
		return 0, fmt.Errorf("pagination value cannot be nil")
	}

	switch reflected.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return reflected.Int(), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		unsigned := reflected.Uint()
		if unsigned > uint64(1<<63-1) {
			return 0, fmt.Errorf("pagination value %d overflows int64", unsigned)
		}
		return int64(unsigned), nil
	default:
		return 0, fmt.Errorf("pagination value must be an integer, got %T", value)
	}
}

func (p *QuerySnake) GetSql() string {
	if !p.isBuild {
		panic("sql not build; call BuildSql or BuildSqlE first")
	}
	return p.lastSql
}

func (p *QuerySnake) GetSqlParams() []interface{} {
	if !p.isBuild {
		panic("sql not build; call BuildSql or BuildSqlE first")
	}
	return append([]interface{}(nil), p.lastParams...)
}

// BuildSql preserves the original fluent API. New code can use BuildSqlE to
// handle invalid builder state without a panic.
func (p *QuerySnake) BuildSql() *QuerySnake {
	query, err := p.BuildSqlE()
	if err != nil {
		panic(err)
	}
	return query
}

// BuildSqlE builds the SELECT statement and returns validation errors.
func (p *QuerySnake) BuildSqlE() (*QuerySnake, error) {
	p.isBuild = false
	p.lastSql = ""
	p.lastParams = nil
	if p.limitErr != nil {
		return nil, fmt.Errorf("invalid limit: %w", p.limitErr)
	}
	if p.offsetErr != nil {
		return nil, fmt.Errorf("invalid offset: %w", p.offsetErr)
	}
	if p.leftJoinErr != nil {
		return nil, p.leftJoinErr
	}
	if strings.TrimSpace(p.field) == "" {
		return nil, fmt.Errorf("select fields cannot be empty")
	}
	if strings.TrimSpace(p.table) == "" {
		return nil, fmt.Errorf("table cannot be empty")
	}

	var sql strings.Builder
	sql.WriteString("select ")
	sql.WriteString(p.field)
	sql.WriteString(" from ")
	sql.WriteString(p.table)
	var params []interface{}
	for _, join := range p.leftJoin {
		if strings.TrimSpace(join.sql) == "" {
			return nil, fmt.Errorf("left join cannot be empty")
		}
		sql.WriteString(" left join ")
		sql.WriteString(join.sql)
		params = append(params, join.params...)
	}

	if len(p.where) > 0 {
		whereSQL, values, err := p.buildWhere()
		if err != nil {
			return nil, err
		}
		sql.WriteString(" where ")
		sql.WriteString(whereSQL)
		params = append(params, values...)
	}

	if len(p.groupBy) > 0 {
		sql.WriteString(" group by ")
		sql.WriteString(strings.Join(p.groupBy, ", "))
	}
	if len(p.having) > 0 {
		sql.WriteString(" having ")
		sql.WriteString(strings.Join(p.having, " AND "))
	}
	if len(p.order) > 0 {
		sql.WriteString(" order by ")
		sql.WriteString(strings.Join(p.order, ", "))
	}
	if p.limit > 0 {
		offset := p.offset
		if offset < 0 {
			offset = 0
		}
		fmt.Fprintf(&sql, " limit %d,%d", offset, p.limit)
	}

	p.lastSql = sql.String()
	p.lastParams = params
	p.isBuild = true
	return p, nil
}

func (p *QuerySnake) buildWhere() (string, []interface{}, error) {
	switch p.whereType {
	case Linker_AND:
		return p.buildAndWhere(p.where...)
	case Linker_OR:
		return p.buildOrdWhere(p.where...)
	case Linker_or_AND_or:
		return p.buildComplexWhere(p.where...)
	case Linker_and_AND_or:
		return p.buildAndOrOrWhere(p.where...)
	default:
		return "", nil, fmt.Errorf("unsupported where linker %d", p.whereType)
	}
}

// buildComplexWhere builds (or-map) AND (or-map) ...
func (p *QuerySnake) buildComplexWhere(complexWhere ...map[string]interface{}) (string, []interface{}, error) {
	if len(complexWhere) < 2 {
		return "", nil, fmt.Errorf("OR-AND-OR conditions require at least two maps")
	}

	whereSQLs := make([]string, 0, len(complexWhere))
	var values []interface{}
	for _, where := range complexWhere {
		whereSQL, args, err := BuildAndOrWhere(where, "or")
		if err != nil {
			return "", nil, err
		}
		whereSQLs = append(whereSQLs, whereSQL)
		values = append(values, args...)
	}
	return strings.Join(whereSQLs, " and "), values, nil
}

func (p *QuerySnake) buildAndWhere(andWhere ...map[string]interface{}) (string, []interface{}, error) {
	if len(andWhere) != 1 {
		return "", nil, fmt.Errorf("AND conditions require exactly one map")
	}
	return BuildAndOrWhere(andWhere[0], "and")
}

func (p *QuerySnake) buildOrdWhere(orWhere ...map[string]interface{}) (string, []interface{}, error) {
	if len(orWhere) != 1 {
		return "", nil, fmt.Errorf("OR conditions require exactly one map")
	}
	return BuildAndOrWhere(orWhere[0], "or")
}

// buildAndOrOrWhere builds (AND-map) AND (OR-map).
func (p *QuerySnake) buildAndOrOrWhere(where ...map[string]interface{}) (string, []interface{}, error) {
	if len(where) != 2 {
		return "", nil, fmt.Errorf("AND-OR conditions require exactly two maps")
	}
	andSQL, andArgs, err := BuildAndOrWhere(where[0], "and")
	if err != nil {
		return "", nil, err
	}
	orSQL, orArgs, err := BuildAndOrWhere(where[1], "or")
	if err != nil {
		return "", nil, err
	}
	return andSQL + " and " + orSQL, append(andArgs, orArgs...), nil
}
