package graph

import (
	"go/build/constraint"
	"slices"
	"strconv"
	"strings"
)

// Go 1.26 支持的目标组合。不可将 GOOS 和 GOARCH 任意搭配，例如 windows/wasm。
var platforms = strings.Fields(`
aix/ppc64 android/386 android/amd64 android/arm android/arm64 darwin/amd64 darwin/arm64
dragonfly/amd64 freebsd/386 freebsd/amd64 freebsd/arm freebsd/arm64 freebsd/riscv64
illumos/amd64 ios/amd64 ios/arm64 js/wasm linux/386 linux/amd64 linux/arm linux/arm64
linux/loong64 linux/mips linux/mips64 linux/mips64le linux/mipsle linux/ppc64 linux/ppc64le
linux/riscv64 linux/s390x netbsd/386 netbsd/amd64 netbsd/arm netbsd/arm64 openbsd/386
openbsd/amd64 openbsd/arm openbsd/arm64 openbsd/ppc64 openbsd/riscv64 plan9/386 plan9/amd64
plan9/arm solaris/amd64 wasip1/wasm windows/386 windows/amd64 windows/arm64`)

func goMinor(tag string) int {
	if !strings.HasPrefix(tag, "go1.") {
		return -1
	}
	n, err := strconv.Atoi(tag[4:])
	if err != nil {
		return -1
	}
	return n
}

func platformMatches(os, arch, tag string) bool {
	switch tag {
	case "unix":
		return !slices.Contains([]string{"windows", "js", "plan9", "wasip1"}, os)
	case "linux":
		return os == "linux" || os == "android"
	case "darwin":
		return os == "darwin" || os == "ios"
	case "solaris":
		return os == "solaris" || os == "illumos"
	}
	return tag == os || tag == arch
}

type buildCases struct {
	versions []int
	custom   map[string]int
	targets  []string
}

func (c *buildCases) collect(tag string) bool {
	if tag == "gc" || tag == "gccgo" {
		tag = "gc"
	}
	switch {
	case tag == "ignore" || tag == "go1":
	case goMinor(tag) >= 0:
		if n := goMinor(tag); !slices.Contains(c.versions, n) {
			c.versions = append(c.versions, n)
		}
	case tag == "unix" || slices.Contains(systems, tag) || slices.Contains(arches, tag):
		c.targets = platforms
	default:
		if _, ok := c.custom[tag]; !ok {
			c.custom[tag] = 1 << len(c.custom)
		}
	}
	return false
}

func (c *buildCases) enabled(target, tag string, version, mask int) bool {
	if tag == "go1" {
		return true
	}
	if minor := goMinor(tag); minor >= 0 {
		return minor <= version
	}
	if tag == "gccgo" {
		return mask&c.custom["gc"] == 0
	}
	os, arch, _ := strings.Cut(target, "/")
	if tag == "cgo" && (arch == "wasm" || os == "plan9" || target == "openbsd/ppc64") {
		return false
	}
	return platformMatches(os, arch, tag) || mask&c.custom[tag] != 0
}

// 各版本标签单调递增，只需尝试表达式所含的版本分界点。穷举设上限，不能证明兼容则不连边。
func overlap(pair [2]string) bool {
	var exprs []constraint.Expr
	c := buildCases{versions: []int{0}, custom: map[string]int{}, targets: []string{"linux/amd64"}}
	for _, condition := range pair {
		if condition == "" {
			continue
		}
		expr, err := constraint.Parse("//go:build " + condition)
		if err != nil {
			return false
		}
		expr.Eval(c.collect)
		exprs = append(exprs, expr)
	}
	if len(exprs) == 0 {
		return true
	}
	if len(c.custom) > 14 {
		return false
	}
	budget := 16384
	for mask := 0; mask < (1 << len(c.custom)); mask++ {
		for _, target := range c.targets {
			for _, version := range c.versions {
				if budget <= 0 {
					return false
				}
				budget--
				match := func(tag string) bool { return c.enabled(target, tag, version, mask) }
				if exprs[0].Eval(match) && (len(exprs) == 1 || exprs[1].Eval(match)) {
					return true
				}
			}
		}
	}
	return false
}
