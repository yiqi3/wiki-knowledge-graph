package quality

import "testing"

func TestVerifyGeneralRules(t *testing.T) {
	code := "func Load(raw []byte) (Config, error) {\n if len(raw) == 0 { return Config{}, errors.New(\"empty\") }\n return decode(raw)\n}"
	base := Evidence{ID: 1, File: "config/load.go", Line: 3, Code: code, Package: "config"}
	cases := []struct {
		name  string
		claim string
		want  string
	}{
		{"supported purpose", "Load 用于解析配置。", Supported},
		{"supported boundary", "输入为空时 Load 返回错误。", Supported},
		{"supported io", "Load 接收字节切片参数并返回配置和错误。", Supported},
		{"supported zero", "空输入时 Load 返回零值配置。", Supported},
		{"unknown symbol", "Parse 用于读取配置。", Unsupported},
		{"purpose drift", "Load 用于加密网络请求。", Unsupported},
		{"boundary missing", "输入超过 32 字节时 Load 返回错误。", Unsupported},
		{"nil guard supported", "输入为 nil 时 Load 返回错误。", Supported},
		{"param mismatch", "Load 接收整数参数。", Unsupported},
		{"zero unsupported", "Load 未初始化时返回默认配置。", Supported},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, reasons := Verify(Case{ID: tc.name, Category: "边界条件", Claim: tc.claim, Section: 3, Evidence: []Evidence{base}, Expected: Supported})
			if got != tc.want {
				t.Fatalf("got %s reasons=%v", got, reasons)
			}
		})
	}
}

func TestVerifyInternalAndCrossSection(t *testing.T) {
	internal := Evidence{ID: 1, File: "internal/impl/ops.go", Line: 3, Code: "func Ops() {}", Package: "impl"}
	if got, _ := Verify(Case{ID: "internal", Category: "用途", Claim: "可使用 impl 完成写入。", Section: 1, Evidence: []Evidence{internal}}); got != Unsupported {
		t.Fatalf("内部包推荐应被拒绝: %s", got)
	}
	if got, _ := Verify(Case{ID: "internal-note", Category: "用途", Claim: "impl 是内部实现，不对外使用。", Section: 1, Evidence: []Evidence{internal}}); got != Supported {
		t.Fatalf("内部说明不应被拒绝: %s", got)
	}
	evidence := Evidence{ID: 1, File: "records/same.go", Line: 3, Code: "func Same(a, b Record) bool { return records.Match(a, b) }", Package: "records"}
	cross := []Case{
		{ID: "modal", Claim: "空输入总是返回错误。", Section: 7, Context: []Section{{Index: 2, Text: "空输入可能返回错误。"}}},
		{ID: "compare", Claim: "使用 records.Match 判断记录是否有效。", Section: 7, Context: []Section{{Index: 4, Text: "使用 records.Match 比较两条记录是否相等。"}}},
		{ID: "order", Claim: "先校验签名再解密数据。", Section: 7, Context: []Section{{Index: 3, Text: "先解密数据再校验签名。"}}},
		{ID: "number", Claim: "最多返回 4 次错误。", Section: 7, Context: []Section{{Index: 2, Text: "最多返回 8 次错误。"}}},
	}
	for _, c := range cross {
		c.Category = "跨章节矛盾"
		c.Evidence = []Evidence{evidence}
		c.Expected = Unsupported
		if got, reasons := Verify(c); got != Unsupported {
			t.Fatalf("%s 应判定矛盾: %s %v", c.ID, got, reasons)
		}
	}
	loadCode := Evidence{ID: 1, File: "config/load.go", Line: 3, Code: "func Load(raw []byte) (Config, error) {\n if len(raw) == 0 { return Config{}, errors.New(\"empty\") }\n return decode(raw)\n}", Package: "config"}
	consistent := Case{ID: "ok", Category: "跨章节矛盾", Claim: "空输入可能返回错误。", Section: 7,
		Context: []Section{{Index: 2, Text: "空输入可能返回错误。"}}, Evidence: []Evidence{loadCode}, Expected: Supported}
	if got, reasons := Verify(consistent); got != Supported {
		t.Fatalf("一致结论误判: %s %v", got, reasons)
	}
}
