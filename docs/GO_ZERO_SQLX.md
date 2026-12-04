# 使用 go-zero sqlx 执行 snake SQL：电商示例

本文用一个虚构的多店铺电商库演示 20 个常见场景。`snake` 负责构造 SQL 和参数，go-zero sqlx 负责连接、执行、扫描和事务。项目需先按自己的数据库类型配置 `sqlx.SqlConn`，然后将它注入 logic/service 和 DAO/Repository。

项目尚未安装依赖时：

```sh
go get github.com/gkuanine/snake github.com/zeromicro/go-zero/core/stores/sqlx
```

当前分页和 `DELETE ... LIMIT` 使用 MySQL 风格语法。其他数据库请核对方言。`snake` 没有 INSERT builder；新增数据使用 go-zero 的 `ExecCtx` 和占位符 SQL。

## 初始化 go-zero sqlx

下面以 MySQL 为例。生产项目应从 go-zero 配置或环境变量读取 DSN，并在服务启动时创建一次 `sqlx.SqlConn`，再注入 logic/service 或 DAO/Repository。

```go
import (
	"os"

	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

func newSQLConn() sqlx.SqlConn {
	return sqlx.NewMysql(os.Getenv("MYSQL_DSN"))
}
```

## 公共类型与执行函数

下面类型只用于示例。表名、列名和排序表达式都是服务端固定字符串；请求值只放在条件 map 的 value 或 `?` 参数中。

```go
import (
	"context"
	"fmt"

	"github.com/gkuanine/snake"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

type EcommerceRow struct {
	ID              int64  `db:"id"`
	ShopID          int64  `db:"shop_id"`
	UserID          int64  `db:"user_id"`
	ProductID       int64  `db:"product_id"`
	CategoryID      int64  `db:"category_id"`
	OrderID         int64  `db:"order_id"`
	Name            string `db:"name"`
	SKU             string `db:"sku"`
	Status          int64  `db:"status"`
	PriceFen        int64  `db:"price_fen"`
	Stock           int64  `db:"stock"`
	Quantity        int64  `db:"quantity"`
	TotalAmountFen  int64  `db:"total_amount_fen"`
	CategoryName    string `db:"category_name"`
	PaymentStatus   int64  `db:"payment_status"`
	ProductCount    int64  `db:"product_count"`
}

func queryRows(ctx context.Context, conn sqlx.Session, builder *snake.QuerySnake, dest interface{}) error {
	query, err := builder.BuildSqlE()
	if err != nil {
		return fmt.Errorf("构建查询 SQL: %w", err)
	}
	return conn.QueryRowsCtx(ctx, dest, query.GetSql(), query.GetSqlParams()...)
}

func queryRow(ctx context.Context, conn sqlx.Session, builder *snake.QuerySnake, dest interface{}) error {
	query, err := builder.BuildSqlE()
	if err != nil {
		return fmt.Errorf("构建查询 SQL: %w", err)
	}
	return conn.QueryRowCtx(ctx, dest, query.GetSql(), query.GetSqlParams()...)
}

func execUpdate(ctx context.Context, conn sqlx.Session, builder *snake.UpdateSnake) (int64, error) {
	update, err := builder.BuildSqlE()
	if err != nil {
		return 0, fmt.Errorf("构建 UPDATE SQL: %w", err)
	}
	result, err := conn.ExecCtx(ctx, update.GetSql(), update.GetSqlParams()...)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

func execDelete(ctx context.Context, conn sqlx.Session, builder *snake.DeleteSnake) (int64, error) {
	del, err := builder.BuildSqlE()
	if err != nil {
		return 0, fmt.Errorf("构建 DELETE SQL: %w", err)
	}
	result, err := conn.ExecCtx(ctx, del.GetSql(), del.GetSqlParams()...)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
```

每个场景片段都可放进 Repository 方法中单独使用。示例里的 `ctx`、`conn`、`shopID`、`productID` 等由业务层传入；`sqlx.SqlConn` 实现了这里使用的 `sqlx.Session`。

## Where 条件怎么用 AND / OR

`Where` 的第一个参数是 `WhereType` 常量，不是 SQL 字符串。`Linker_OR` 是单独的 OR，只接收一个条件 map，并用 OR 连接 map 里的条件。Go 常量名区分大小写，调用时照常量名原样书写。

| 常量 | map 数量 | map 内连接 | map 之间连接 |
| --- | ---: | --- | --- |
| `Linker_AND` | 1 | AND | — |
| `Linker_OR` | 1 | OR | — |
| `Linker_or_AND_or` | 至少 2 | 每个 map 内 OR | 各 map 之间 AND |
| `Linker_and_AND_or` | 恰好 2 | 第一个 map 内 AND，第二个 map 内 OR | 两组之间 AND |

例如，场景 3 的 SQL 是 `where (p.shop_id = ?) and (p.name like ? or p.sku like ?)`，参数顺序是 `shopID`、`%keyword%`、`%keyword%`。map 的条件会按 key 排序后生成 SQL 和参数，所以应以这里展示的顺序传值。

`.Where(...)` 应传上表中的 `snake.Linker_*` 常量。

下面展示单独的 OR 和两种分组。例子里的 `GetSql()` 保留 `?`，`GetSqlParams()` 按占位符顺序提供参数：

```go
orQuery, err := snake.NewQuerySnake().Select("p.id").From("products p").
	Where(snake.Linker_OR, map[string]interface{}{"p.status": 1, "p.stock >": 0}).
	BuildSqlE()
if err != nil {
	return err
}
fmt.Printf("SQL: %s\nParams: %v\n", orQuery.GetSql(), orQuery.GetSqlParams())
// SQL:    select p.id from products p where (p.status = ? or p.stock > ?)
// Params: [1 0]

groupQuery, err := snake.NewQuerySnake().Select("p.id").From("products p").
	Where(snake.Linker_or_AND_or,
		map[string]interface{}{"p.name like": "%phone%", "p.sku like": "%phone%"},
		map[string]interface{}{"p.status": 1, "p.stock >": 0}).
	BuildSqlE()
if err != nil {
	return err
}
fmt.Printf("SQL: %s\nParams: %v\n", groupQuery.GetSql(), groupQuery.GetSqlParams())
// SQL:    select p.id from products p where (p.name like ? or p.sku like ?) and (p.status = ? or p.stock > ?)
// Params: [%phone% %phone% 1 0]
```

## 20 个电商常见场景

下面的 SQL 是构造器返回的 SQL 文本；`?` 对应后面列出的绑定参数，参数不会被拼进 SQL 字符串。分页示例按 `pageSize = 20`、`offset = 40` 展示；场景 4 假设传入两个商品 ID。

### 1. 查询店铺在售商品

```go
builder := snake.NewQuerySnake().Select("p.id, p.name, p.sku, p.price_fen, p.stock").
	From("products p").
	Where(snake.Linker_AND, map[string]interface{}{"p.shop_id": shopID, "p.status": 1, "p.deleted_at": snake.IsNull}).
	Order("p.id desc").Limit(20).Offset(0)
var rows []EcommerceRow
err := queryRows(ctx, conn, builder, &rows)
```

**对应 SQL：**

~~~sql
select p.id, p.name, p.sku, p.price_fen, p.stock from products p where (p.deleted_at IS NULL and p.shop_id = ? and p.status = ?) order by p.id desc limit 0,20
~~~

**绑定参数顺序：** [shopID, 1]


### 2. 按商品名称模糊搜索

```go
builder := snake.NewQuerySnake().Select("p.id, p.name, p.price_fen").
	From("products p").
	Where(snake.Linker_AND, map[string]interface{}{"p.shop_id": shopID, "p.name like": "%" + keyword + "%"}).
	Order("p.name asc").Limit(pageSize).Offset(offset)
var rows []EcommerceRow
err := queryRows(ctx, conn, builder, &rows)
```

**对应 SQL：**

~~~sql
select p.id, p.name, p.price_fen from products p where (p.name like ? and p.shop_id = ?) order by p.name asc limit 40,20
~~~

**绑定参数顺序：** ["%" + keyword + "%", shopID]


`keyword` 作为绑定值传入。`%` 是 LIKE 搜索通配符；它不会把值拼成 SQL 语法。

### 3. 按名称或 SKU 搜索

```go
builder := snake.NewQuerySnake().Select("p.id, p.name, p.sku").From("products p").
	Where(snake.Linker_and_AND_or,
		map[string]interface{}{"p.shop_id": shopID},
		map[string]interface{}{"p.name like": "%" + keyword + "%", "p.sku like": "%" + keyword + "%"})
var rows []EcommerceRow
err := queryRows(ctx, conn, builder, &rows)
```

**对应 SQL：**

~~~sql
select p.id, p.name, p.sku from products p where (p.shop_id = ?) and (p.name like ? or p.sku like ?)
~~~

**绑定参数顺序：** [shopID, "%" + keyword + "%", "%" + keyword + "%"]


`Linker_and_AND_or` 表示“第一组条件 AND (第二组条件 OR)”。

### 4. 按一批商品 ID 查询

```go
builder := snake.NewQuerySnake().Select("id, name, stock").From("products").
	Where(snake.Linker_AND, map[string]interface{}{"shop_id": shopID, "id in": productIDs})
var rows []EcommerceRow
err := queryRows(ctx, conn, builder, &rows)
```

**对应 SQL：**

~~~sql
select id, name, stock from products where (id in (?, ?) and shop_id = ?)
~~~

**绑定参数顺序：** [101, 102, shopID]（假设 productIDs 为 []int64{101, 102}；每个 ID 对应一个 ?）


空切片会生成 `IN (NULL)`，不会意外查出所有商品。

### 5. 查询已软删除或未软删除商品

```go
builder := snake.NewQuerySnake().Select("id, name").From("products").
	Where(snake.Linker_AND, map[string]interface{}{"shop_id": shopID, "deleted_at": snake.IsNotNull})
var rows []EcommerceRow
err := queryRows(ctx, conn, builder, &rows)
```

**对应 SQL：**

~~~sql
select id, name from products where (deleted_at IS NOT NULL and shop_id = ?)
~~~

**绑定参数顺序：** [shopID]


`IsNull` 和 `IsNotNull` 会生成 `IS NULL` / `IS NOT NULL`，不要写成 `= nil`。

### 6. LEFT JOIN 时只关联启用的分类

```go
builder := snake.NewQuerySnake().Select("p.id, p.name, c.name AS category_name").
	From("products p").
	LeftJoinOnWhere("categories c", "c.id = p.category_id", map[string]interface{}{"c.status": 1}).
	Where(snake.Linker_AND, map[string]interface{}{"p.shop_id": shopID})
var rows []EcommerceRow
err := queryRows(ctx, conn, builder, &rows)
```

**对应 SQL：**

~~~sql
select p.id, p.name, c.name AS category_name from products p left join categories c on (c.id = p.category_id) and (c.status = ?) where (p.shop_id = ?)
~~~

**绑定参数顺序：** [1, shopID]


分类状态条件放在 `ON` 中，商品即使没有启用分类也会保留。

### 7. 只查询属于启用分类的商品

```go
builder := snake.NewQuerySnake().Select("p.id, p.name, c.name AS category_name").
	From("products p").
	LeftJoin("categories c", "c.id = p.category_id").
	Where(snake.Linker_AND, map[string]interface{}{"p.shop_id": shopID, "c.status": 1})
var rows []EcommerceRow
err := queryRows(ctx, conn, builder, &rows)
```

**对应 SQL：**

~~~sql
select p.id, p.name, c.name AS category_name from products p left join categories c on c.id = p.category_id where (c.status = ? and p.shop_id = ?)
~~~

**绑定参数顺序：** [1, shopID]


这里的右表条件在外层 WHERE，会排除没有匹配分类的商品。若要保留这些商品，使用场景 6。

### 8. 查询订单并在 ON 中关联成功支付记录

```go
builder := snake.NewQuerySnake().Select("o.id, o.user_id, o.total_amount_fen, pay.status AS payment_status").
	From("orders o").
	LeftJoin("payments pay", "pay.order_id = o.id AND pay.status = ?", 2).
	Where(snake.Linker_AND, map[string]interface{}{"o.shop_id": shopID}).
	Order("o.id desc").Limit(pageSize).Offset(offset)
var rows []EcommerceRow
err := queryRows(ctx, conn, builder, &rows)
```

**对应 SQL：**

~~~sql
select o.id, o.user_id, o.total_amount_fen, pay.status AS payment_status from orders o left join payments pay on pay.order_id = o.id AND pay.status = ? where (o.shop_id = ?) order by o.id desc limit 40,20
~~~

**绑定参数顺序：** [2, shopID]


JOIN 条件中的 `?` 对应后面的参数；JOIN 参数会按 SQL 顺序先于 WHERE 参数。

### 9. 按订单状态和时间范围筛选

```go
builder := snake.NewQuerySnake().Select("id, user_id, status, total_amount_fen").From("orders").
	Where(snake.Linker_AND, map[string]interface{}{"shop_id": shopID, "status": orderStatus, "created_at >=": startTime, "created_at <=": endTime})
var rows []EcommerceRow
err := queryRows(ctx, conn, builder, &rows)
```

**对应 SQL：**

~~~sql
select id, user_id, status, total_amount_fen from orders where (created_at <= ? and created_at >= ? and shop_id = ? and status = ?)
~~~

**绑定参数顺序：** [endTime, startTime, shopID, orderStatus]


构造器没有 `BETWEEN`，用 `>=` 和 `<=` 两个条件表达区间。

### 10. 查询待支付或待发货订单

```go
builder := snake.NewQuerySnake().Select("id, user_id, status, total_amount_fen").From("orders").
	Where(snake.Linker_AND, map[string]interface{}{"shop_id": shopID, "status in": []int{1, 2}})
var rows []EcommerceRow
err := queryRows(ctx, conn, builder, &rows)
```

**对应 SQL：**

~~~sql
select id, user_id, status, total_amount_fen from orders where (shop_id = ? and status in (?, ?))
~~~

**绑定参数顺序：** [shopID, 1, 2]


多个候选状态用 `IN` 更简洁，也避免手工组合 OR 条件。

### 11. 查询订单明细和商品名称

```go
builder := snake.NewQuerySnake().Select("oi.order_id, oi.product_id, oi.quantity, p.name").
	From("order_items oi").
	LeftJoin("products p ON p.id = oi.product_id").
	Where(snake.Linker_AND, map[string]interface{}{"oi.order_id": orderID, "oi.shop_id": shopID})
var rows []EcommerceRow
err := queryRows(ctx, conn, builder, &rows)
```

**对应 SQL：**

~~~sql
select oi.order_id, oi.product_id, oi.quantity, p.name from order_items oi left join products p ON p.id = oi.product_id where (oi.order_id = ? and oi.shop_id = ?)
~~~

**绑定参数顺序：** [orderID, shopID]


多个 JOIN 可作为多个固定 SQL 片段传入；片段不能来自用户输入。

### 12. 按分类统计商品数量

```go
builder := snake.NewQuerySnake().Select("category_id, COUNT(*) AS product_count").
	From("products").
	Where(snake.Linker_AND, map[string]interface{}{"shop_id": shopID, "status": 1}).
	GroupBy("category_id")
var rows []EcommerceRow
err := queryRows(ctx, conn, builder, &rows)
```

**对应 SQL：**

~~~sql
select category_id, COUNT(*) AS product_count from products where (shop_id = ? and status = ?) group by category_id
~~~

**绑定参数顺序：** [shopID, 1]


### 13. 用 HAVING 筛出库存总量偏低的分类

```go
builder := snake.NewQuerySnake().Select("category_id, SUM(stock) AS stock").
	From("products").
	Where(snake.Linker_AND, map[string]interface{}{"shop_id": shopID}).
	GroupBy("category_id").
	Having("SUM(stock) < 100")
var rows []EcommerceRow
err := queryRows(ctx, conn, builder, &rows)
```

**对应 SQL：**

~~~sql
select category_id, SUM(stock) AS stock from products where (shop_id = ?) group by category_id having SUM(stock) < 100
~~~

**绑定参数顺序：** [shopID]


`Having` 接收原始 SQL 片段。示例中的阈值是代码常量；不要把请求输入拼进去。

### 14. 合并当前订单和历史订单

```go
history := snake.NewQuerySnake().Select("id, user_id, status, total_amount_fen").
	From("orders_archive").
	Where(snake.Linker_AND, map[string]interface{}{"shop_id": shopID})
builder := snake.NewQuerySnake().Select("id, user_id, status, total_amount_fen").
	From("orders").
	Where(snake.Linker_AND, map[string]interface{}{"shop_id": shopID}).
	UnionAll(history).Order("id desc").Limit(pageSize).Offset(offset)
var rows []EcommerceRow
err := queryRows(ctx, conn, builder, &rows)
```

**对应 SQL：**

~~~sql
(select id, user_id, status, total_amount_fen from orders where (shop_id = ?)) union all (select id, user_id, status, total_amount_fen from orders_archive where (shop_id = ?)) order by id desc limit 40,20
~~~

**绑定参数顺序：** [shopID, shopID]


分支列的数量、顺序和类型要兼容。根查询上的排序和分页作用于合并结果。

### 15. 分页列表的总数查询

```go
builder := snake.NewQuerySnake().Select("COUNT(1) AS product_count").
	From("products").
	Where(snake.Linker_AND, map[string]interface{}{"shop_id": shopID, "status": 1})
var result EcommerceRow
err := queryRow(ctx, conn, builder, &result)
```

**对应 SQL：**

~~~sql
select COUNT(1) AS product_count from products where (shop_id = ? and status = ?)
~~~

**绑定参数顺序：** [shopID, 1]


总数查询单独构造，不要复用带 `Limit`、`Offset` 的列表 SQL。

### 16. 新建商品

`snake` 不提供 INSERT builder，直接用带占位符的 `ExecCtx`：

```go
_, err := conn.ExecCtx(ctx,
	"insert into products (shop_id, name, sku, price_fen, stock, status) values (?, ?, ?, ?, ?, ?)",
	shopID, name, sku, priceFen, 0, 1,
)
```

**对应 SQL：**

~~~sql
insert into products (shop_id, name, sku, price_fen, stock, status) values (?, ?, ?, ?, ?, ?)
~~~

**绑定参数顺序：** [shopID, name, sku, priceFen, 0, 1]


### 17. 乐观锁更新订单状态

```go
builder := snake.NewUpdateSnake().Table("orders").
	Update(map[string]interface{}{"status": 2}).
	Where(map[string]interface{}{"shop_id": shopID, "id": orderID, "status": 1})
affected, err := execUpdate(ctx, conn, builder)
if err == nil && affected == 0 {
	// 订单不存在，或状态已经被其他请求修改。
}
```

**对应 SQL：**

~~~sql
update orders set status = ? where (id = ? and shop_id = ? and status = ?)
~~~

**绑定参数顺序：** [2, orderID, shopID, 1]


把原状态放进 WHERE，可以避免覆盖并发更新。

### 18. 恢复商品的软删除标记

```go
builder := snake.NewUpdateSnake().Table("products").
	Update(map[string]interface{}{"deleted_at": snake.IsNull}).
	Where(map[string]interface{}{"shop_id": shopID, "id": productID})
affected, err := execUpdate(ctx, conn, builder)
```

**对应 SQL：**

~~~sql
update products set deleted_at = NULL where (id = ? and shop_id = ?)
~~~

**绑定参数顺序：** [productID, shopID]


### 19. 原子扣减库存

```go
builder := snake.NewUpdateSnake().Table("products").
	Update(map[string]interface{}{"stock": snake.UnsafeSQL("stock - 1")}).
	Where(map[string]interface{}{"shop_id": shopID, "id": productID, "stock >=": 1})
affected, err := execUpdate(ctx, conn, builder)
if err == nil && affected == 0 {
	// 商品不存在或库存不足。
}
```

**对应 SQL：**

~~~sql
update products set stock = stock - 1 where (id = ? and shop_id = ? and stock >= ?)
~~~

**绑定参数顺序：** [productID, shopID, 1]


`UnsafeSQL` 会绕过参数绑定。这里仅使用代码写死的算术表达式；不能把请求参数拼入该表达式。若扣减数量是动态值，使用自己写的参数化 SQL：`UPDATE products SET stock = stock - ? WHERE id = ? AND stock >= ?`。

### 20. 分批清理过期购物车记录

```go
builder := snake.NewDeleteSnake().Table("cart_items").
	Where(map[string]interface{}{"shop_id": shopID, "status": 0, "created_at <": cutoff}).
	MaxRows(500)
affected, err := execDelete(ctx, conn, builder)
```

**对应 SQL：**

~~~sql
delete from cart_items where (created_at < ? and shop_id = ? and status = ?) limit 500
~~~

**绑定参数顺序：** [cutoff, shopID, 0]


有 WHERE 时 `MaxRows` 限制本条 DELETE。若确实要无条件清理，必须显式加 `AllowAllRows().MaxRows(500)`；不要把空条件误当成全量删除授权。

## 事务示例

使用 `TransactCtx` 把同一个事务 session 传给 DAO 方法；事务里任意一步返回错误，go-zero 会回滚：

```go
err := conn.TransactCtx(ctx, func(txCtx context.Context, session sqlx.Session) error {
	if _, err := session.ExecCtx(txCtx,
		"insert into orders (id, shop_id, user_id, status, total_amount_fen) values (?, ?, ?, ?, ?)",
		orderID, shopID, userID, 1, totalAmountFen,
	); err != nil {
		return err
	}
	_, err := execUpdate(txCtx, session, snake.NewUpdateSnake().Table("products").
		Update(map[string]interface{}{"stock": snake.UnsafeSQL("stock - 1")}).
		Where(map[string]interface{}{"shop_id": shopID, "id": productID, "stock >=": 1}))
	return err
})
```

事务示例里的 `stock - 1` 是固定表达式。动态扣减值应改为显式占位符 SQL。安全边界和更多参数绑定示例见[SQL 安全使用说明](../SQL_SECURITY.md)。
