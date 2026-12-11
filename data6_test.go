package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"net"
	"sort"
	"strings"
	"testing"
)

// handWrittenTables pairs each hand-maintained address table with the runtime
// map it feeds, so the structural checks below cover both IPv4 and IPv6.
// The file names are resolved relative to the package directory, which is the
// working directory `go test` sets up.
var handWrittenTables = []struct {
	file  string
	ident string
	size  func() int
}{
	{"data.go", "IPMap", func() int { return len(IPMap) }},
	{"data6.go", "IPMap6", func() int { return len(IPMap6) }},
}

// ipv6PrefixOwner maps the /20 blocks the data uses to the ISP that owns them:
// 2408:8000::/20 is China Unicom, 2409:8000::/20 China Mobile, 240e::/20
// China Telecom.
var ipv6PrefixOwner = map[string]string{
	"2408": "联通",
	"2409": "移动",
	"240e": "电信",
}

// districtByRegion is the province -> district mapping the metrics labels use.
var districtByRegion = map[string]string{
	"北京": "华北", "天津": "华北", "河北": "华北", "山西": "华北", "内蒙古": "华北",
	"辽宁": "东北", "吉林": "东北", "黑龙江": "东北",
	"上海": "华东", "江苏": "华东", "浙江": "华东", "安徽": "华东", "福建": "华东",
	"江西": "华东", "山东": "华东",
	"河南": "华中", "湖北": "华中", "湖南": "华中",
	"广东": "华南", "广西": "华南", "海南": "华南",
	"重庆": "西南", "四川": "西南", "贵州": "西南", "云南": "西南", "西藏": "西南",
	"陕西": "西北", "甘肃": "西北", "青海": "西北", "宁夏": "西北", "新疆": "西北",
}

// TestIPMapsNoDuplicateKeys guards the hand-written data tables: assigning the
// same address twice silently keeps only the last value, which is how several
// provinces' samples ended up pointing at one address. Duplicates must be
// resolved in the data, not papered over at runtime.
func TestIPMapsNoDuplicateKeys(t *testing.T) {
	for _, table := range handWrittenTables {
		t.Run(table.file, func(t *testing.T) {
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, table.file, nil, 0)
			if err != nil {
				t.Fatalf("parse %s: %v", table.file, err)
			}

			seen := map[string]token.Pos{}
			entries := 0
			for _, decl := range file.Decls {
				fn, ok := decl.(*ast.FuncDecl)
				if !ok || fn.Name.Name != "init" || fn.Body == nil {
					continue
				}
				ast.Inspect(fn.Body, func(n ast.Node) bool {
					assign, ok := n.(*ast.AssignStmt)
					if !ok {
						return true
					}
					for _, lhs := range assign.Lhs {
						index, ok := lhs.(*ast.IndexExpr)
						if !ok {
							continue
						}
						ident, ok := index.X.(*ast.Ident)
						if !ok || ident.Name != table.ident {
							continue
						}
						key, ok := index.Index.(*ast.BasicLit)
						if !ok || key.Kind != token.STRING {
							continue
						}
						entries++
						if prev, exists := seen[key.Value]; exists {
							t.Errorf("duplicate %s key %s at %s (first at %s)",
								table.ident, key.Value, fset.Position(assign.Pos()), fset.Position(prev))
							continue
						}
						seen[key.Value] = assign.Pos()
					}
					return true
				})
			}

			if entries == 0 {
				t.Fatalf("found no %s assignments in %s", table.ident, table.file)
			}
			// A map keeps one entry per unique key, so the runtime size must
			// equal the number of literal assignments; anything else means two
			// keys collided at runtime (e.g. different literal spellings).
			if got := table.size(); got != entries {
				t.Errorf("%s literal assignments=%d but runtime map size=%d (duplicate keys?)",
					table.ident, entries, got)
			}
		})
	}
}

// TestIPMap6ISPMatchesPrefix catches rows whose ISP field contradicts the
// address block: 2408/2409/240e belong to Unicom/Mobile/Telecom respectively.
func TestIPMap6ISPMatchesPrefix(t *testing.T) {
	for addr, info := range IPMap6 {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			t.Errorf("bad key %q: %v", addr, err)
			continue
		}
		if port != "80" {
			t.Errorf("%s: port=%q, want 80", addr, port)
		}
		labels := strings.Split(host, ":")
		owner, ok := ipv6PrefixOwner[labels[0]]
		if !ok {
			t.Errorf("%s: unexpected IPv6 prefix %q", addr, labels[0])
			continue
		}
		if info.ISP != owner {
			t.Errorf("%s (%s): ISP=%q, but the %s::/20 block belongs to %s",
				addr, info.Region, info.ISP, labels[0], owner)
		}
		if info.Version != "6" {
			t.Errorf("%s: Version=%q, want 6", addr, info.Version)
		}
	}
}

// TestIPMapsRegionDistrictConsistent pins the hand-written province -> district
// mapping for both tables.
func TestIPMapsRegionDistrictConsistent(t *testing.T) {
	check := func(t *testing.T, addr string, info IPGeoInfo) {
		want, ok := districtByRegion[info.Region]
		if !ok {
			t.Errorf("%s: unknown region %q", addr, info.Region)
			return
		}
		if info.District != want {
			t.Errorf("%s (%s): District=%q, want %q", addr, info.Region, info.District, want)
		}
	}
	t.Run("data.go", func(t *testing.T) {
		for addr, info := range IPMap {
			check(t, addr, info)
			if info.Version != "4" {
				t.Errorf("%s: Version=%q, want 4", addr, info.Version)
			}
		}
	})
	t.Run("data6.go", func(t *testing.T) {
		for addr, info := range IPMap6 {
			check(t, addr, info)
		}
	})
}

// TestIPMap6ReportsCrossProvincePrefixes is a report, not an assertion: the
// table currently maps a few /64s to several provinces, which cannot be true
// (one /64 is one subscriber network), but the source of truth is unconfirmed,
// so the rows are kept as-is. Run with -v to see the list.
func TestIPMap6ReportsCrossProvincePrefixes(t *testing.T) {
	byPrefix := map[string]map[string][]string{}
	for addr, info := range IPMap6 {
		host, _, err := net.SplitHostPort(addr)
		if err != nil {
			continue
		}
		labels := strings.Split(host, ":")
		if len(labels) < 4 {
			continue
		}
		prefix := strings.Join(labels[:4], ":")
		if byPrefix[prefix] == nil {
			byPrefix[prefix] = map[string][]string{}
		}
		byPrefix[prefix][info.Region] = append(byPrefix[prefix][info.Region], addr)
	}

	var prefixes []string
	for prefix, regions := range byPrefix {
		if len(regions) > 1 {
			prefixes = append(prefixes, prefix)
		}
	}
	sort.Strings(prefixes)
	if len(prefixes) == 0 {
		return
	}
	for _, prefix := range prefixes {
		regions := make([]string, 0, len(byPrefix[prefix]))
		for region := range byPrefix[prefix] {
			regions = append(regions, region)
		}
		sort.Strings(regions)
		t.Logf("warning: /64 %s is mapped to %v; source data needs verification", prefix, regions)
	}
}
