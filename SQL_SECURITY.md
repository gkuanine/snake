# SQL 安全使用说明

本文说明如何使用 `snake` 绑定 SQL 值，以及哪些 SQL 片段必须由代码固定或经过白名单校验。`snake` 是 SQL 构造器，不是 SQL 解析器，也不会自动清理所有 SQL 字符串。

## 核心规则

1. **所有外部输入值都作为绑定参数传入。** 不要把请求参数、设备上报值、消息内容或配置输入拼接进 SQL。
2. **表名、列名、排序方向等 SQL 标识符不能用 `?` 绑定。** 必须来自代码常量，或先通过严格白名单映射为固定片段。
3. **执行时同时传入 SQL 和参数。** 使用 `GetSql()` 与 `GetSqlParams()` 调用数据库接口，不要把参数自行替换进 SQL。

默认的 `Where`、`Update` 和 `Delete` value 都会绑定为参数。需要显式插入数据库表达式时，可以将值包成 `snake.UnsafeSQL("...")`；这会跳过参数绑定，表达式会直接进入 SQL。只传入代码中固定的表达式，绝不能包裹请求参数、设备数据或配置输入。

```go
query, err := snake.NewQuerySnake().
	Select("id").
	From("device").
	Where(snake.Linker_AND, map[string]interface{}{
		"updated_at >": snake.UnsafeSQL("CURRENT_TIMESTAMP - INTERVAL 1 DAY"),
	}).
	BuildSqlE()
```

上例中的表达式不会出现在 `GetSqlParams()` 中。`UnsafeSQL` 适用于条件右侧表达式、`IN` 的完整右侧表达式以及 `Update` 字段值；空表达式会由构造器报错。该 API 名称刻意提示风险。通用库不自行写标准输出或全局日志；应用若允许此用法，应在调用点通过项目日志记录功能开警告，并且不要把密码、令牌或个人信息写入日志。

绑定参数只能保护“值”，不能保护 SQL 结构。把不可信字符串放进 `Select`、`Table`、`LeftJoin`、`GroupBy`、`Having`、`Order` 或条件 map 的 key，仍然可能造成 SQL 注入。

## 安全绑定值

```go
query, err := snake.NewQuerySnake().
	Select("d.id, d.name, e.title").
	From("device d").
	LeftJoin("event e", "e.device_id = d.id AND e.status = ?", eventStatus).
	Where(snake.Linker_AND, map[string]interface{}{
		"d.tenant_id": tenantID,
		"d.name like": "%" + keyword + "%",
	}).
	BuildSqlE()
if err != nil {
	return err
}

err = conn.QueryRowsCtx(ctx, &devices, query.GetSql(), query.GetSqlParams()...)
```

`eventStatus`、`tenantID` 和 `keyword` 都作为参数绑定。`LeftJoin` 中 ON 子句的 `?` 按出现顺序对应后续参数；占位符数量必须与参数数量一致，JOIN 参数会先于外层 WHERE 参数传给数据库。`Where`、`Update` 和 `Delete` 中 map 的 value 也会绑定为参数。`in` 条件支持切片并展开为多个占位符；原始 ON 字符串中的 `IN (?)` 不会自动展开切片。

`LeftJoinOnWhere` 可用于将右表过滤条件生成为 ON 子句条件：

```go
query, err := snake.NewQuerySnake().
	Select("d.id, e.title").
	From("device d").
	LeftJoinOnWhere("event e", "e.device_id = d.id", map[string]interface{}{
		"e.status": eventStatus,
	}).
	BuildSqlE()
```

## UNION 分支参数

`Union` 和 `UnionAll` 接收独立的查询构造器。每个分支的条件值都会参数化，最终参数顺序与 SQL 中分支的先后顺序一致：根查询在前，后续分支依次排列。根查询的 `Order`、`Limit`、`Offset` 用于合并后的结果；不要把外部输入拼入任一分支的字段、表名或排序表达式。

```go
oldQuery := snake.NewQuerySnake().
	Select("id, name").
	From("device_archive").
	Where(snake.Linker_AND, map[string]interface{}{"status": oldStatus})

query, err := snake.NewQuerySnake().
	Select("id, name").
	From("device").
	Where(snake.Linker_AND, map[string]interface{}{"status": currentStatus}).
	UnionAll(oldQuery).
	Order("id desc").
	Limit(20).
	Offset(0).
	BuildSqlE()
```

不要使用 `fmt.Sprintf` 或字符串拼接把值插入 SQL：

```go
// 不安全：输入被当作 SQL 语法执行。
sqlText := fmt.Sprintf("SELECT * FROM device WHERE name = '%s'", request.Name)
```

应改用条件 map 或 `?` 与参数列表：

```go
query, err := snake.NewQuerySnake().
	Select("id, name").
	From("device").
	Where(snake.Linker_AND, map[string]interface{}{"name": request.Name}).
	BuildSqlE()
```

## 动态表名、字段名和排序

数据库驱动不能把表名、列名或 `ASC`/`DESC` 当作普通值绑定。因此，下面这些位置都应只接收可信的代码常量或白名单结果：

- `Select` 的字段表达式
- `From` 或兼容别名 `Table` 的表表达式
- `LeftJoin` 和 `LeftJoinOnWhere` 的表名及 ON 表达式
- `GroupBy`、`Having`、`Order` 的表达式
- `Where`、`Update`、`Delete` 条件 map 的 key
- `Update` 的字段名
- `UnsafeSQL(...)` 的表达式（该 API 会有意绕开绑定参数）

例如，不能直接把请求中的排序字段传给 `Order`：

```go
// 不安全：request.Sort 可能包含 SQL 语法。
query.Order(request.Sort)
```

先将外部选项映射到代码内的固定列名：

```go
sortColumns := map[string]string{
	"createdAt": "d.created_at",
	"name":      "d.name",
}
column, ok := sortColumns[request.Sort]
if !ok {
	return errors.New("不支持的排序字段")
}

direction := "ASC"
if request.Desc {
	direction = "DESC"
}
query.Order(column + " " + direction)
```

白名单中的 SQL 片段必须由服务端代码定义。不要仅依赖前端校验、正则替换、转义引号或“看起来不像 SQL”的判断。

## LEFT JOIN 条件

需要把值条件放在 LEFT JOIN 的 ON 子句时，用参数绑定：

```go
LeftJoin("event e", "e.device_id = d.id AND e.status = ?", eventStatus)
```

如果 `1` 是代码中写死的 SQL 常量，直接写 `e.status = 1` 不会因这个常量本身产生注入风险：

```go
LeftJoin("event e", "e.device_id = d.id AND e.status = 1")
```

但 ON 条件字符串是原样写入 SQL 的；若 `status` 来自请求、设备数据或其他外部输入，不要拼接成 `... e.status = " + request.Status`，应改用 `?` 和参数。绑定参数也能正确处理引号、特殊字符和不同数据类型。

不要这样拼接：

```go
// 不安全：eventStatus 直接进入 SQL。
LeftJoin("event e", "e.device_id = d.id AND e.status = " + request.Status)
```

右表条件放进 ON 会保留没有匹配右表记录的左表行；放进最外层 WHERE 可能过滤这些行。这是查询语义区别，参数绑定本身不会改变它。

## 构建与执行

优先使用 `BuildSqlE()` 并处理错误，再把 SQL 和参数分别交给数据库驱动：

```go
query, err := builder.BuildSqlE()
if err != nil {
	return err
}
rows, err := db.QueryContext(ctx, query.GetSql(), query.GetSqlParams()...)
```

不要调用 `GetSql()` 后用格式化字符串手工替换 `?`。参数应始终作为单独的参数列表传给驱动。日志中如需记录 SQL，请避免记录密码、令牌、个人信息等敏感参数；可记录语句模板、参数数量和脱敏后的值。

## DELETE 保护

`DeleteSnake` 要求 WHERE 条件。无 WHERE 的全表删除必须显式调用 `AllowAllRows()` 并设置正数 `MaxRows(n)`。这是误删保护，不替代参数绑定，也不替代业务授权和执行后的 `RowsAffected()` 检查。

## 从旧版迁移

- 普通的 `LeftJoin("event e", "e.device_id = d.id")` 调用保持不变。
- SELECT 查询中的 `Table("device")` 可保持原样，也可改用等价的 `From("device")`。
- `LeftJoinOn("event e", condition, args...)` 改为 `LeftJoin("event e", condition, args...)`。
- `LeftJoin` 的参数类型由 `...string` 改为 `...interface{}`。直接传入若干字符串的旧调用不变；若原来使用 `joins []string` 并写作 `LeftJoin(joins...)`，需转换成 `[]interface{}`：

```go
joins := []string{"event e ON e.device_id = d.id"}
joinArgs := make([]interface{}, len(joins))
for i, join := range joins {
	joinArgs[i] = join
}
query.LeftJoin(joinArgs...)
```

如果把 `LeftJoin` 方法值赋给 `func(...string)` 类型变量，也需要同步调整类型。`LeftJoinOn` 在 v1.0.0 中已移除。
