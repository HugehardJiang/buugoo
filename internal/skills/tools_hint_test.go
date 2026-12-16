package skills

import (
	"reflect"
	"strings"
	"testing"

	"github.com/HugehardJiang/buugoo/internal/store"
)

func TestNetworkHint(t *testing.T) {
	out := `{"ok": false, "error": "<urlopen error [Errno -3] Temporary failure in name resolution>"}`
	if h := networkHint(false, out); !strings.Contains(h, "脚本可联网") {
		t.Fatal(h)
	}
	if h := networkHint(true, out); !strings.Contains(h, "Docker") {
		t.Fatal(h)
	}
	if h := networkHint(false, "晴，16℃"); h != "" {
		t.Fatal(h)
	}
}

func TestToolsDeterministicOrder(t *testing.T) {
	m := &Manager{}
	a := []store.Skill{
		{Name: "zeta", Description: "z"},
		{Name: "alpha", Description: "a"},
		{Name: "beta", Description: "b"},
	}
	b := []store.Skill{a[1], a[2], a[0]}
	ta := Tools(m, a, nil, nil)
	tb := Tools(m, b, nil, nil)
	if len(ta) == 0 || ta[0].Hint != tb[0].Hint {
		t.Fatalf("hint 不一致:\na=%q\nb=%q", ta[0].Hint, tb[0].Hint)
	}
	propsA := ta[0].Def.Parameters["properties"].(map[string]any)["name"].(map[string]any)["enum"]
	propsB := tb[0].Def.Parameters["properties"].(map[string]any)["name"].(map[string]any)["enum"]
	if !reflect.DeepEqual(propsA, propsB) {
		t.Fatalf("enum 顺序不一致: a=%v b=%v", propsA, propsB)
	}
}
