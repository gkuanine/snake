package snake

import (
	"fmt"
	"strings"
)

// DeleteSnake 通过链式 API 构造受行数约束的 DELETE 语句。构造器有可变状态，不支持多个 goroutine 共享；每次删除应创建独立实例。
type DeleteSnake struct {
	table      string
	where      map[string]interface{}
	lastSql    string
	lastParams []interface{}
	isBuild    bool
	maxRows    int64
	allowAll   bool
	buildErr   error
}

// NewDeleteSnake 创建一个空的 DELETE 语句构造器。
func NewDeleteSnake() *DeleteSnake {
	return &DeleteSnake{}
}

// Table 设置要删除数据的表。表表达式会直接拼入 SQL，不能传入不可信内容。
func (p *DeleteSnake) Table(table string) *DeleteSnake {
	p.table = table
	return p
}

// Where 设置 DELETE 的 AND 条件。未设置条件时，BuildSqlE 要求同时调用 AllowAllRows 和 MaxRows；map key 遵循 BuildAndOrWhere 的格式。
func (p *DeleteSnake) Where(where map[string]interface{}) *DeleteSnake {
	p.where = where
	return p
}

// MaxRows 设置本次 DELETE 最多删除的行数，接受大于零的 Go 整数，并生成 MySQL 风格的 DELETE ... LIMIT，由数据库在单条语句中执行限制。
// 后续传入有效值会清除之前记录的 MaxRows 校验错误。
func (p *DeleteSnake) MaxRows(maxRows interface{}) *DeleteSnake {
	value, err := integerValue(maxRows)
	if err != nil {
		p.buildErr = err
		return p
	}
	if value <= 0 {
		p.buildErr = fmt.Errorf("delete row limit must be greater than zero")
		return p
	}
	p.maxRows = value
	p.buildErr = nil
	return p
}

// AllowAllRows 显式允许构建不带 WHERE 的 DELETE；还必须设置 MaxRows，避免无上限删除。
func (p *DeleteSnake) AllowAllRows() *DeleteSnake {
	p.allowAll = true
	return p
}

// BuildSql 构建 DELETE 语句并返回构造器，保留旧链式 API；语句无效时会 panic。需要处理构建错误时请使用 BuildSqlE。
func (p *DeleteSnake) BuildSql() *DeleteSnake {
	del, err := p.BuildSqlE()
	if err != nil {
		panic(err)
	}
	return del
}

// BuildSqlE 构建 DELETE 语句；参数或条件无效时返回错误，不会 panic。
func (p *DeleteSnake) BuildSqlE() (*DeleteSnake, error) {
	p.isBuild = false
	p.lastSql = ""
	p.lastParams = nil
	if p.buildErr != nil {
		return nil, p.buildErr
	}
	if strings.TrimSpace(p.table) == "" {
		return nil, fmt.Errorf("delete table cannot be empty")
	}

	sql := "delete from " + p.table
	if len(p.where) == 0 {
		if !p.allowAll {
			return nil, fmt.Errorf("DELETE requires a WHERE condition; call AllowAllRows explicitly for a full-table delete")
		}
		if p.maxRows <= 0 {
			return nil, fmt.Errorf("full-table DELETE requires MaxRows")
		}
	} else {
		whereSQL, values, err := BuildAndOrWhere(p.where, "and")
		if err != nil {
			return nil, err
		}
		sql += " where " + whereSQL
		p.lastParams = append(p.lastParams, values...)
	}
	if p.maxRows > 0 {
		sql += fmt.Sprintf(" limit %d", p.maxRows)
	}

	p.lastSql = sql
	p.isBuild = true
	return p, nil
}

// GetSql 返回最近一次成功构建的 SQL。BuildSql 或 BuildSqlE 尚未成功时会 panic。
func (p *DeleteSnake) GetSql() string {
	if !p.isBuild {
		panic("sql not build; call BuildSql or BuildSqlE first")
	}
	return p.lastSql
}

// GetSqlParams 返回最近一次成功构建的绑定参数副本，并复制其中的 []byte 值。BuildSql 或 BuildSqlE 尚未成功时会 panic。
func (p *DeleteSnake) GetSqlParams() []interface{} {
	if !p.isBuild {
		panic("sql not build; call BuildSql or BuildSqlE first")
	}
	return copySQLParams(p.lastParams)
}
