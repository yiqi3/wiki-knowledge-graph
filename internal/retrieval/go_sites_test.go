package retrieval

import (
	"strconv"
	"strings"
	"testing"
)

func TestStaticBinding(t *testing.T) {
	q := SiteQuery{Kind: Registration, Name: "queue_status"}
	check := func(body, next string, ok bool) {
		t.Helper()
		got, found := FindGoSite("package api\nfunc init(){"+body+"}", q)
		if ok != found || got.Next != next || ok && (got.Line != 2 || got.Package != "api") {
			t.Errorf("%s 匹配 %+v，是否命中 %t", body, got, found)
		}
	}
	const bind = `router.RegisterMethod(&Spec{Name:"queue_status"},status)`
	check(bind, "status", true)
	check(bind+";"+strings.ReplaceAll(bind, ",status)", ",other)"), "", true)
	check("status:=lookup();"+bind, "", false)
	check(`register(Spec{Method:"queue_status"},proxy.Status)`, "", false)
	check(`add(Spec{Name:"queue_"+"status"},status)`, "", false)
	check(`ignore(Spec{Name:"queue_status"},status)`, "", false)
	check(`add(Spec{Name:"queue_status_v2"},status)`, "", false)
	check("/*"+bind+"*/", "", false)
}

func TestBindingTypes(t *testing.T) {
	q := SiteQuery{Kind: Handler, Name: "start"}
	for decl, next := range map[string]string{
		"func start(ctx Context, opts *StartInput){}": "StartInput",
		"func start(a Args,b OtherRequest){}":         "",
		"func start(opts other.Options){}":            "",
		"func start(p int){}":                         "",
	} {
		if got, ok := FindGoSite("package p\n"+decl, q); !ok || got.Next != next {
			t.Errorf("%s 得到 %+v", decl, got)
		}
	}
	if _, ok := FindGoSite("package p\nfunc (s S) start(p *StartInput){}", q); ok {
		t.Fatal("同名方法误判为顶层函数")
	}
	q = SiteQuery{Kind: Parameter, Name: "StartInput"}
	if _, ok := FindGoSite("package p\nfunc local(){type StartInput int}", q); ok {
		t.Fatal("误用局部类型")
	}
	if _, ok := FindGoSite("package p\ntype StartInput struct{", q); ok {
		t.Fatal("忽略了语法错误")
	}
}

func TestSQLLocation(t *testing.T) {
	table := SiteQuery{Kind: TableAccess, Name: "queue_rows"}
	ddl := SiteQuery{Kind: TableSchema, Name: table.Name}
	field := SiteQuery{Kind: ColumnAccess, Name: "item_id", Table: table.Name}
	for _, c := range []struct {
		q   SiteQuery
		sql string
		hit bool
	}{
		{table, "SELECT * FROM main.[Queue_Rows]", true},
		{table, "insert into `queue_rows`(item_id) values(?)", true},
		{table, "SELECT 1 FROM inbox JOIN QUEUE_ROWS ON TRUE", true},
		{table, "CREATE TABLE queue_rows(id integer)", false},
		{table, "SELECT 1 FROM queue_rows_archive", false},
		{table, "UPDATE queue_rows%s SET id=?", false},
		{table, "SELECT 'FROM queue_rows' FROM archive -- JOIN queue_rows", false},
		{table, "SELECT 'it''s FROM queue_rows' FROM archive", false},
		{table, "SELECT * FROM archive /* FROM queue_rows */", false},
		{table, "SELECT * FROM queue_rows.other", false},
		{ddl, "-- 版本 2\nCREATE VIRTUAL TABLE IF NOT EXISTS queue_rows using fts5(v)", true},
		{ddl, "ALTER TABLE queue_rows ADD COLUMN item_id INTEGER", false},
		{field, "UPDATE queue_rows SET item_id=? WHERE status=0", true},
		{field, "SELECT item_id FROM archive WHERE id=1; SELECT id FROM queue_rows", false},
		{field, "SELECT id FROM queue_rows WHERE id=:item_id", false},
		{field, "SELECT 'item_id' FROM queue_rows", false},
		{field, "SELECT other.item_id FROM queue_rows JOIN other ON true", false},
		{field, "SELECT item_id FROM queue_rows JOIN other ON true", false},
		{field, "SELECT queue_rows.item_id FROM queue_rows JOIN other ON true", true},
	} {
		got, ok := FindGoSite("package p\nconst stmt="+strconv.Quote(c.sql), c.q)
		if ok != c.hit || ok && got.Line != 2 {
			t.Errorf("%s 定位 %+v，是否命中 %t", c.sql, got, ok)
		}
	}
	if _, ok := FindGoSite("package p\nvar stmt=\"SELECT * FROM queue_rows\"+suffix", table); ok {
		t.Fatal("把动态表名匹配为静态表")
	}
	for _, eol := range []string{"\n", "\r\n"} {
		source := strings.Join([]string{"package p", "const q=`SELECT", "item_id", "FROM queue_rows`"}, eol)
		got, ok := FindGoSite(source, table)
		if !ok || got.Line != 4 {
			t.Error(got, ok)
		}
	}
}
