package snake

import (
	"fmt"
	"reflect"
	"strings"
)

// NullType 表示 SQL NULL 判断或更新值。
type NullType byte

// WhereType 表示 QuerySnake.Where 中各条件 map 的组合方式。
type WhereType byte

const (
	_ NullType = iota
	// IsNull 用于生成 WHERE 的 IS NULL 条件，或 UPDATE 中的 SQL NULL 值。
	IsNull
	// IsNotNull 用于生成 WHERE 的 IS NOT NULL 条件。
	IsNotNull

	// Linker_AND 使用 AND 连接一个条件 map 中的各项。
	Linker_AND WhereType = iota
	// Linker_OR 使用 OR 连接一个条件 map 中的各项。
	Linker_OR
	// Linker_or_AND_or 使用 OR 连接每个 map 内的条件，再使用 AND 连接各 map；至少需要两个 map。
	Linker_or_AND_or
	// Linker_and_AND_or 使用 AND 连接第一个 map、使用 OR 连接第二个 map，再用 AND 连接两组；需要两个 map。
	Linker_and_AND_or
)

// QuerySnake 通过链式 API 构造带参数的 SELECT 语句及 UNION 集合查询。构造器有可变状态，不支持多个 goroutine 共享；每次查询应创建独立实例。
type QuerySnake struct {
	field       string
	table       string
	leftJoin    []joinClause
	leftJoinErr error
	unions      []unionClause
	unionErr    error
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

type unionClause struct {
	query *QuerySnake
	all   bool
}

// NewQuerySnake 创建一个空的 SELECT 查询构造器。
func NewQuerySnake() *QuerySnake {
	return &QuerySnake{}
}

// Select 设置 SELECT 字段表达式，多个字段以逗号连接。字段表达式会直接拼入 SQL，不能传入不可信内容。
func (p *QuerySnake) Select(fields ...string) *QuerySnake {
	p.field = strings.Join(fields, ", ")
	return p
}

// Field 是 Select 的兼容别名，保留给旧代码使用。
func (p *QuerySnake) Field(fields ...string) *QuerySnake {
	return p.Select(fields...)
}

// Table 设置 FROM 表达式。该表达式会直接拼入 SQL，不能传入不可信内容。
// 新代码也可以使用语义更明确的 From。
func (p *QuerySnake) Table(table string) *QuerySnake {
	p.table = table
	return p
}

// From 设置 SELECT 语句的 FROM 表达式，与 Table 等价；新查询建议使用 From。
// 表达式会直接拼入 SQL，不能传入不可信内容。
func (p *QuerySnake) From(table string) *QuerySnake {
	return p.Table(table)
}

// LeftJoin 设置 LEFT JOIN 片段，或通过 table、ON 条件和参数添加关联。
// 仅传字符串时支持旧用法：LeftJoin("event e", "e.device_id = d.id")；也可传入一个或多个不带 LEFT JOIN 前缀的 SQL 片段。
// 绑定参数时使用 LeftJoin("event e", "e.device_id = d.id AND e.status = ?", 1)，每次参数化调用追加一个 JOIN。
// 原始 SQL 片段会直接拼入语句，不能包含不可信输入。参数类型从 ...string 改为 ...interface{} 后，[]string... 展开调用需要转换为 []interface{}。
func (p *QuerySnake) LeftJoin(leftJoin ...interface{}) *QuerySnake {
	if len(leftJoin) == 0 {
		p.leftJoin = nil
		return p
	}

	table, tableIsString := leftJoin[0].(string)
	if len(leftJoin) >= 3 && tableIsString {
		condition, conditionIsString := leftJoin[1].(string)
		if conditionIsString && strings.Contains(condition, "?") {
			if strings.TrimSpace(table) == "" {
				p.leftJoinErr = fmt.Errorf("left join table cannot be empty")
				return p
			}
			p.leftJoin = append(p.leftJoin, joinClause{
				sql:    strings.TrimSpace(table) + " on " + strings.TrimSpace(condition),
				params: copySQLParams(leftJoin[2:]),
			})
			return p
		}
	}

	fragments := make([]string, 0, len(leftJoin))
	for _, item := range leftJoin {
		fragment, ok := item.(string)
		if !ok {
			p.leftJoinErr = fmt.Errorf("带参数的 LeftJoin 需要 table、包含 ? 的 ON 条件和绑定值")
			return p
		}
		fragments = append(fragments, fragment)
	}

	if len(fragments) == 2 && looksLikeJoinCondition(fragments[1]) {
		if strings.TrimSpace(fragments[0]) == "" {
			p.leftJoinErr = fmt.Errorf("left join table cannot be empty")
			return p
		}
		p.leftJoin = []joinClause{{sql: strings.TrimSpace(fragments[0]) + " on " + strings.TrimSpace(fragments[1])}}
		return p
	}

	p.leftJoin = make([]joinClause, 0, len(fragments))
	for _, fragment := range fragments {
		p.leftJoin = append(p.leftJoin, joinClause{sql: fragment})
	}
	return p
}

// LeftJoinOnWhere 添加一个 LEFT JOIN，并将 conditions 中的条件以 AND 追加到 ON 子句。
// conditions 使用与 BuildAndOrWhere 相同的列名和操作符格式；onArgs 先绑定 onCondition 中的 ?，再绑定 map 条件值。
// 右表条件放在 ON 中时，左表没有匹配记录的行仍会保留。
func (p *QuerySnake) LeftJoinOnWhere(table, onCondition string, conditions map[string]interface{}, onArgs ...interface{}) *QuerySnake {
	if strings.TrimSpace(table) == "" || strings.TrimSpace(onCondition) == "" {
		p.leftJoinErr = fmt.Errorf("left join table and ON condition cannot be empty")
		return p
	}

	joinSQL := strings.TrimSpace(table) + " on (" + strings.TrimSpace(onCondition) + ")"
	args := copySQLParams(onArgs)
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

// Union 追加一个 UNION 分支，数据库会去除合并结果中的重复行。
// query 中的字段数量、顺序和兼容类型应与当前查询一致；各分支自己的 Where、GroupBy、Having 作用于对应分支，根查询的 Order、Limit、Offset 作用于最终结果。
func (p *QuerySnake) Union(query *QuerySnake) *QuerySnake {
	return p.addUnion(query, false)
}

// UnionAll 追加一个 UNION ALL 分支，保留合并结果中的重复行。
// query 中的字段数量、顺序和兼容类型应与当前查询一致；各分支自己的 Where、GroupBy、Having 作用于对应分支，根查询的 Order、Limit、Offset 作用于最终结果。
func (p *QuerySnake) UnionAll(query *QuerySnake) *QuerySnake {
	return p.addUnion(query, true)
}

// addUnion 保存一个集合操作分支；分支在最终构建 SQL 时递归构建。
func (p *QuerySnake) addUnion(query *QuerySnake, all bool) *QuerySnake {
	if query == nil {
		p.unionErr = fmt.Errorf("UNION 分支不能为 nil")
		return p
	}
	p.unions = append(p.unions, unionClause{query: query, all: all})
	return p
}

// looksLikeJoinCondition 判断 value 是否像 LeftJoin 旧版双字符串用法中的 ON 条件。
func looksLikeJoinCondition(value string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	return strings.Contains(value, "=") && !strings.Contains(value, " on ") &&
		!strings.Contains(value, " join ")
}

// Where 设置外层 WHERE 条件及其组合方式。所需 map 数量由 whereType 决定，map key 遵循 BuildAndOrWhere 的格式。
func (p *QuerySnake) Where(whereType WhereType, where ...map[string]interface{}) *QuerySnake {
	p.where = where
	p.whereType = whereType
	return p
}

// GroupBy 设置 GROUP BY 表达式。表达式会直接拼入 SQL，不能传入不可信内容。
func (p *QuerySnake) GroupBy(groupBy ...string) *QuerySnake {
	p.groupBy = append([]string(nil), groupBy...)
	return p
}

// Having 设置 HAVING 表达式，多个表达式以 AND 连接。表达式会直接拼入 SQL，不能传入不可信内容。
func (p *QuerySnake) Having(having ...string) *QuerySnake {
	p.having = append([]string(nil), having...)
	return p
}

// Order 设置 ORDER BY 表达式。表达式会直接拼入 SQL，不能传入不可信内容；动态排序字段应使用白名单映射。
func (p *QuerySnake) Order(order ...string) *QuerySnake {
	p.order = append([]string(nil), order...)
	return p
}

// Limit 设置最多返回的行数，接受 int、int64 等 Go 整数类型；非整数错误由 BuildSqlE 返回。正数会生成 LIMIT，零或负数不生成 LIMIT。
func (p *QuerySnake) Limit(limit interface{}) *QuerySnake {
	p.limit, p.limitErr = integerValue(limit)
	return p
}

// Offset 设置 LIMIT 查询要跳过的行数，接受 int、int64 等 Go 整数类型；非整数错误由 BuildSqlE 返回。负数在构建时按零处理。
func (p *QuerySnake) Offset(offset interface{}) *QuerySnake {
	p.offset, p.offsetErr = integerValue(offset)
	return p
}

// integerValue 将 Go 整数转为 int64；nil、非整数和超出 int64 范围的无符号整数会返回错误。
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

// GetSql 返回最近一次成功构建的 SQL。BuildSql 或 BuildSqlE 尚未成功时会 panic。
func (p *QuerySnake) GetSql() string {
	if !p.isBuild {
		panic("sql not build; call BuildSql or BuildSqlE first")
	}
	return p.lastSql
}

// GetSqlParams 返回最近一次成功构建的绑定参数副本，并复制其中的 []byte 值。BuildSql 或 BuildSqlE 尚未成功时会 panic。
func (p *QuerySnake) GetSqlParams() []interface{} {
	if !p.isBuild {
		panic("sql not build; call BuildSql or BuildSqlE first")
	}
	return copySQLParams(p.lastParams)
}

// BuildSql 构建 SELECT 或 UNION 语句并返回构造器，保留旧链式 API；查询无效时会 panic。需要处理构建错误时请使用 BuildSqlE。
func (p *QuerySnake) BuildSql() *QuerySnake {
	query, err := p.BuildSqlE()
	if err != nil {
		panic(err)
	}
	return query
}

// BuildSqlE 构建 SELECT 或 UNION 语句；参数、分支或条件无效时返回错误，不会 panic。
func (p *QuerySnake) BuildSqlE() (*QuerySnake, error) {
	p.isBuild = false
	p.lastSql = ""
	p.lastParams = nil
	sqlText, params, err := p.buildSQL()
	if err != nil {
		return nil, err
	}
	p.lastSql = sqlText
	p.lastParams = params
	p.isBuild = true
	return p, nil
}

// buildSQL 构建当前查询及其 UNION 分支；作为分支时，本地排序和分页保留在括号内。
func (p *QuerySnake) buildSQL() (string, []interface{}, error) {
	return p.buildSQLWithSeen(make(map[*QuerySnake]bool))
}

// buildSQLWithSeen 检查并阻止 UNION 分支形成循环引用。
func (p *QuerySnake) buildSQLWithSeen(seen map[*QuerySnake]bool) (string, []interface{}, error) {
	if seen[p] {
		return "", nil, fmt.Errorf("UNION 查询不能循环引用")
	}
	seen[p] = true
	defer delete(seen, p)

	if p.unionErr != nil {
		return "", nil, p.unionErr
	}
	body, params, err := p.buildSelectBody()
	if err != nil {
		return "", nil, err
	}

	if len(p.unions) == 0 {
		var sql strings.Builder
		sql.WriteString(body)
		p.appendOrderLimit(&sql)
		return sql.String(), params, nil
	}

	var sql strings.Builder
	sql.WriteByte('(')
	sql.WriteString(body)
	sql.WriteByte(')')
	for i, union := range p.unions {
		if union.query == nil {
			return "", nil, fmt.Errorf("UNION 第 %d 个分支不能为 nil", i+1)
		}
		branchSQL, branchParams, buildErr := union.query.buildSQLWithSeen(seen)
		if buildErr != nil {
			return "", nil, fmt.Errorf("构建 UNION 第 %d 个分支失败: %w", i+1, buildErr)
		}
		sql.WriteString(" union")
		if union.all {
			sql.WriteString(" all")
		}
		sql.WriteString(" (")
		sql.WriteString(branchSQL)
		sql.WriteByte(')')
		params = append(params, branchParams...)
	}
	p.appendOrderLimit(&sql)
	return sql.String(), params, nil
}

// buildSelectBody 构建 SELECT 到 HAVING 子句；排序和分页由 buildSQL 追加。
func (p *QuerySnake) buildSelectBody() (string, []interface{}, error) {
	if p.limitErr != nil {
		return "", nil, fmt.Errorf("invalid limit: %w", p.limitErr)
	}
	if p.offsetErr != nil {
		return "", nil, fmt.Errorf("invalid offset: %w", p.offsetErr)
	}
	if p.leftJoinErr != nil {
		return "", nil, p.leftJoinErr
	}
	if strings.TrimSpace(p.field) == "" {
		return "", nil, fmt.Errorf("select fields cannot be empty")
	}
	if strings.TrimSpace(p.table) == "" {
		return "", nil, fmt.Errorf("table cannot be empty")
	}

	var sql strings.Builder
	sql.WriteString("select ")
	sql.WriteString(p.field)
	sql.WriteString(" from ")
	sql.WriteString(p.table)
	var params []interface{}
	for _, join := range p.leftJoin {
		if strings.TrimSpace(join.sql) == "" {
			return "", nil, fmt.Errorf("left join cannot be empty")
		}
		sql.WriteString(" left join ")
		sql.WriteString(join.sql)
		params = append(params, join.params...)
	}

	if len(p.where) > 0 {
		whereSQL, values, err := p.buildWhere()
		if err != nil {
			return "", nil, err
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
	return sql.String(), params, nil
}

// appendOrderLimit 在 SQL 末尾追加 ORDER BY 和 LIMIT；UNION 根查询调用时作用于合并结果。
func (p *QuerySnake) appendOrderLimit(sql *strings.Builder) {
	if len(p.order) > 0 {
		sql.WriteString(" order by ")
		sql.WriteString(strings.Join(p.order, ", "))
	}
	if p.limit > 0 {
		offset := p.offset
		if offset < 0 {
			offset = 0
		}
		fmt.Fprintf(sql, " limit %d,%d", offset, p.limit)
	}
}

// buildWhere 根据 whereType 构建外层 WHERE 表达式。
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

// buildComplexWhere 使用 AND 连接两个或更多 OR 条件组。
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

// buildAndWhere 使用 AND 连接且只接受一个条件 map。
func (p *QuerySnake) buildAndWhere(andWhere ...map[string]interface{}) (string, []interface{}, error) {
	if len(andWhere) != 1 {
		return "", nil, fmt.Errorf("AND conditions require exactly one map")
	}
	return BuildAndOrWhere(andWhere[0], "and")
}

// buildOrdWhere 使用 OR 连接且只接受一个条件 map。
func (p *QuerySnake) buildOrdWhere(orWhere ...map[string]interface{}) (string, []interface{}, error) {
	if len(orWhere) != 1 {
		return "", nil, fmt.Errorf("OR conditions require exactly one map")
	}
	return BuildAndOrWhere(orWhere[0], "or")
}

// buildAndOrOrWhere 使用 AND 连接一个 AND 条件组和一个 OR 条件组。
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
