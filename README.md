# snake

`snake` 是一个轻量的 Go SQL 构造器，返回 SQL 字符串和绑定参数。它可以配合 GORM 的 `Raw` 使用，也可以配合 go-zero 的 `sqlx.SqlConn` 使用。

## 查询

```go
where := map[string]interface{}{
	"d.tenant_id": tenantID,
	"d.status":    status,
	"d.name like": "%" + keyword + "%",
}

query, err := snake.NewQuerySnake().
	Select("d.id, d.name, e.name as event_name").
	Table("device d").
	LeftJoinOn("event e", "e.id = d.event_id").
	Where(snake.Linker_AND, where).
	Order("d.id desc").
	Limit(pageSize).
	Offset(offset).
	BuildSqlE()
if err != nil {
	return err
}

var devices []Device
err = db.Raw(query.GetSql(), query.GetSqlParams()...).Scan(&devices).Error
```

`Limit` 和 `Offset` 接受 `int`、`int64` 等 Go 整数类型。`LeftJoin` 可以接收完整的 JOIN 片段，也可以接收 `(table, onCondition)`；新代码建议用 `LeftJoinOn` 明确表达。

## go-zero sqlx

```go
query, err := snake.NewQuerySnake().
	Select("id, name, status").
	Table("device").
	Where(snake.Linker_AND, map[string]interface{}{"tenant_id": tenantID}).
	BuildSqlE()
if err != nil {
	return err
}

var devices []Device
err = conn.QueryRowsCtx(ctx, &devices, query.GetSql(), query.GetSqlParams()...)
```

## 条件与更新

条件 map 的 key 是字段名，可在字段名后写一个支持的操作符：`=`, `!=`, `<>`, `>`, `>=`, `<`, `<=`, `like`, `in`。值通过 `?` 参数传递。`in` 接受切片并展开成相应数量的占位符；空切片生成始终不匹配的 `IN (NULL)`。

```go
ids := []int64{1, 2, 3}
query, err := snake.NewQuerySnake().
	Select("id, name").
	Table("device").
	Where(snake.Linker_AND, map[string]interface{}{"id in": ids}).
	BuildSqlE()
if err != nil {
	return err
}
// query.GetSql() is safe to pass to QueryRowsCtx or GORM Raw.
```

```go
update, err := snake.NewUpdateSnake().
	Table("device").
	Update(map[string]interface{}{"status": 2, "remark": "offline"}).
	Where(map[string]interface{}{"id": 10}).
	BuildSqlE()
if err != nil {
	return err
}
_, err = conn.ExecCtx(ctx, update.GetSql(), update.GetSqlParams()...)
```

分页列表的总数查询应单独构造一个不带 `Limit`、`Offset` 的查询，避免把分页条件带入 count SQL。

Update 和 delete 都要求有条件。空 WHERE 不会构造语句。确实需要全表删除时，必须显式调用 `AllowAllRows()` 并设置 `MaxRows(n)`：

```go
del, err := snake.NewDeleteSnake().
	Table("device_log").
	AllowAllRows().
	MaxRows(500).
	BuildSqlE()
```

`MaxRows` 使用 MySQL 风格的 `DELETE ... LIMIT n`，由数据库在单条语句中限制删除量，不会先查数量再删除。它限制的是每条 SQL；如果多个并发任务需要共同遵守一个全局删除上限，需要由数据库事务/锁或任务调度来协调。语句执行后，应用仍应检查 `sql.Result.RowsAffected()`；构造器无法提前知道条件命中了几行。

## 兼容旧调用

现有 `BuildSql()` 链式 API 保留。它在构造失败时会 panic；新代码建议使用 `BuildSqlE()` 并处理错误。`Field()` 保留为 `Select()` 的别名。

## SQL 片段安全

表名、字段、JOIN、排序、分组、HAVING 和条件 map 的 key 都是 SQL 片段，必须来自代码常量或可信白名单，不能直接使用用户输入。条件 map 的 value 才会作为绑定参数处理。

当前分页和删除行数限制使用 MySQL 语法；其他数据库方言需自行确认兼容性。
