# snake

`snake` 是一个轻量的 Go SQL 构造器，返回 SQL 字符串和绑定参数。它可以配合 GORM 的 `Raw` 使用，也可以配合 go-zero 的 `sqlx.SqlConn` 使用。SQL 片段与绑定参数的安全使用方式见[《SQL 安全使用说明》](SQL_SECURITY.md)。

电商虚拟业务的完整集成指南（各含 20 个常见场景，并列出生成 SQL 和绑定参数）：[GORM 使用指南](docs/GORM.md) · [go-zero sqlx 使用指南](docs/GO_ZERO_SQLX.md)。

## 查询

```go
where := map[string]interface{}{
	"d.tenant_id": tenantID,
	"d.status":    status,
	"d.name like": "%" + keyword + "%",
}

query, err := snake.NewQuerySnake().
	Select("d.id, d.name, e.name as event_name").
	From("device d").
	LeftJoin("event e", "e.id = d.event_id").
	Where(snake.Linker_AND, where).
	Order("d.id desc").
	Limit(pageSize).
	Offset(offset).
	BuildSqlE()
if err != nil {
	return err
}

sqlText := query.GetSql()
sqlParams := query.GetSqlParams()
// 把 sqlText 和 sqlParams 分别交给 GORM 或 go-zero 执行；见上方两份集成指南。
```

例如，假设 `pageSize = 10`、`offset = 20`，这段代码生成的 SQL 是：

~~~sql
select d.id, d.name, e.name as event_name from device d left join event e on e.id = d.event_id where (d.name like ? and d.status = ? and d.tenant_id = ?) order by d.id desc limit 20,10
~~~

绑定参数顺序是 `["%" + keyword + "%", status, tenantID]`。SQL 保留 `?` 占位符，值由 GORM 或 go-zero 作为参数传入。

`Limit` 和 `Offset` 接受 `int`、`int64` 等 Go 整数类型。`QuerySnake` 新代码建议使用 `From()` 表达 SELECT 的 FROM 子句；原 `Table()` 仍兼容。`LeftJoin` 支持旧的两个字符串用法，也支持将 ON 条件参数化，例如 `LeftJoin("event e", "e.device_id = d.id AND e.status = ?", status)`。`LeftJoinOn` 已移除，旧调用请按此格式迁移。

## LEFT JOIN 的内部与外部条件

```go
query, err := snake.NewQuerySnake().
	Select("d.id, d.name, e.title").
	From("device d").
	LeftJoinOnWhere(
		"event e",
		"e.device_id = d.id",
		map[string]interface{}{"e.status": 1},
	).
	Where(snake.Linker_AND, map[string]interface{}{"d.tenant_id": tenantID}).
	BuildSqlE()
```

这会把 `e.status = ?` 放进 JOIN 的 `ON`，把 `d.tenant_id = ?` 放进外层 `WHERE`。右表条件放在 `ON` 时，仍会保留没有匹配活动的设备；若放进外层 `WHERE`，没有匹配活动的设备可能被过滤掉。简单参数化 ON 条件可直接使用 `LeftJoin(table, condition, args...)`。

对应 SQL 是：

~~~sql
select d.id, d.name, e.title from device d left join event e on (e.device_id = d.id) and (e.status = ?) where (d.tenant_id = ?)
~~~

参数顺序是 `[1, tenantID]`：JOIN 的 ON 参数先于 WHERE 参数。

例如，若想保留所有 A，只把符合条件的 B 关联上：

```sql
SELECT * FROM a
LEFT JOIN b ON a.x = b.x AND b.x > 1;
```

对只引用 B 的过滤条件，这与 `LEFT JOIN (SELECT * FROM b WHERE b.x > 1) b ON a.x = b.x` 语义相同。写成派生表不保证更快：优化器可能把派生表合并或下推过滤条件，具体取决于数据库、索引和数据分布。若写成 `LEFT JOIN b ON a.x = b.x WHERE b.x > 1`，没有匹配 B 的 A 行会被外层 `WHERE` 删除，结果通常等价于内连接，语义已经不同。

条件放在 `ON` 或 `WHERE` 不会单独决定性能；执行计划、数据量和索引更关键。MySQL 可以合并派生表，也可以物化派生表，因此把 B 写成 `LEFT JOIN (SELECT ... WHERE ...)` 不保证更快。为 JOIN 关联列及常用过滤列建立合适索引，并用数据库的 `EXPLAIN ANALYZE` 检查实际查询计划。

## UNION 与 UNION ALL

多个查询分支可以用 `Union` 或 `UnionAll` 合并。所有分支必须返回相同数量、顺序兼容且类型兼容的列。每个分支可单独设置自己的 `Where`、`GroupBy` 和 `Having`；根查询上的 `Order`、`Limit`、`Offset` 会作用于合并后的结果。

```go
archiveQuery := snake.NewQuerySnake().
	Select("id, name").
	From("device_archive").
	Where(snake.Linker_AND, map[string]interface{}{"status": status})

query, err := snake.NewQuerySnake().
	Select("id, name").
	From("device").
	Where(snake.Linker_AND, map[string]interface{}{"status": status}).
	UnionAll(archiveQuery).
	Order("id desc").
	Limit(20).
	Offset(0).
	BuildSqlE()
```

`UnionAll` 保留重复行，通常用于不需要去重的分表或归档表合并；`Union` 由数据库按所选列组成的整行去除重复项，并非只按某个 ID 去重。排序和分页应放在根查询上，以便对合并后的整体结果生效。分支自己的 `Order`、`Limit`、`Offset` 放在该分支内部；分支排序通常要和分支分页一起使用，最终输出顺序仍应由根查询的 `Order` 指定。

假设 `status = 1`，这段代码生成的 SQL 和参数为：

~~~sql
(select id, name from device where (status = ?)) union all (select id, name from device_archive where (status = ?)) order by id desc limit 0,20
~~~

参数顺序是 `[status, status]`，也就是 `[1, 1]`。

## 条件与更新

条件 map 的 key 是字段名，可在字段名后写一个支持的操作符：`=`, `!=`, `<>`, `>`, `>=`, `<`, `<=`, `like`, `in`。值通过 `?` 参数传递。`in` 接受切片并展开成相应数量的占位符；空切片生成始终不匹配的 `IN (NULL)`。

```go
ids := []int64{1, 2, 3}
query, err := snake.NewQuerySnake().
	Select("id, name").
	From("device").
	Where(snake.Linker_AND, map[string]interface{}{"id in": ids}).
	BuildSqlE()
if err != nil {
	return err
}
// query.GetSql() 和 query.GetSqlParams() 可传入 QueryRowsCtx 或 GORM Raw 执行。
```

假设 `ids = []int64{1, 2, 3}`，生成的 SQL 和参数为：

~~~sql
select id, name from device where (id in (?, ?, ?))
~~~

参数顺序是 `[1, 2, 3]`。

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

生成的 SQL 和参数为：

~~~sql
update device set remark = ?, status = ? where (id = ?)
~~~

参数顺序是 `["offline", 2, 10]`；SET 字段和值也会按字段名排序。

分页列表的总数查询应单独构造一个不带 `Limit`、`Offset` 的查询，避免把分页条件带入 count SQL。

Update 和 delete 都要求有条件。空 WHERE 不会构造语句。确实需要全表删除时，必须显式调用 `AllowAllRows()` 并设置 `MaxRows(n)`：

```go
del, err := snake.NewDeleteSnake().
	Table("device_log").
	AllowAllRows().
	MaxRows(500).
	BuildSqlE()
```

该显式全表删除示例生成 `delete from device_log limit 500`，没有绑定参数。

`MaxRows` 使用 MySQL 风格的 `DELETE ... LIMIT n`，由数据库在单条语句中限制删除量，不会先查数量再删除。它限制的是每条 SQL；如果多个并发任务需要共同遵守一个全局删除上限，需要由数据库事务/锁或任务调度来协调。语句执行后，应用仍应检查 `sql.Result.RowsAffected()`；构造器无法提前知道条件命中了几行。

## 兼容旧调用

现有 `BuildSql()` 链式 API 保留。它在构造失败时会 panic；新代码建议使用 `BuildSqlE()` 并处理错误。`Field()` 保留为 `Select()` 的别名。

## SQL 片段安全

表名、字段、JOIN、排序、分组、HAVING 和条件 map 的 key 都是 SQL 片段，必须来自代码常量或可信白名单，不能直接使用用户输入。条件 map 的普通 value 默认作为绑定参数；只有显式使用 `UnsafeSQL(...)` 时才会跳过参数绑定，具体风险和示例见[安全说明](SQL_SECURITY.md)。

当前分页和删除行数限制使用 MySQL 语法；其他数据库方言需自行确认兼容性。

## 当前支持范围

当前构造器覆盖常用的 SELECT、LEFT JOIN、条件、分组、排序、分页、UNION/UNION ALL、UPDATE 和受保护的 DELETE。暂未提供 INSERT、CTE 等专用构造方法；复杂或暂未支持的查询可使用数据库原生 SQL 接口，并按[安全说明](SQL_SECURITY.md)绑定参数。

## 并发与生命周期

查询、更新、删除构造器都是可变对象，**不能在多个 goroutine 间共享后同时调用或构建**。在每个请求或每条 SQL 的作用域内创建独立构造器；构建完成后，将 SQL 和参数交给数据库执行。`BuildAndOrWhere` 可被并发调用读取同一个只读 map，但调用期间不能修改该 map。

当前实现没有启动后台 goroutine，也没有全局缓存、连接池或 finalizer。构造器会保留 SQL、参数和查询分支，直到构造器本身可被 GC 回收；不要把已构建的 builder 长期放在全局变量或缓存里复用。重复构建、并发构造器压力测试和 `-benchmem` 基准见 `snake_concurrency_test.go`。
