package rtm

import (
	"strings"
	"testing"

	"cnb.cool/hanyuxin/panel/internal/aptrepo"
	"cnb.cool/hanyuxin/panel/internal/region"
)

func TestRuntimeSourcesFollowEgressRegion(t *testing.T) {
	cases := []struct{ lang, source, code, want string }{
		{"nodejs", "auto", region.China, "aliyun"},
		{"nodejs", "auto", region.Abroad, "official"},
		{"golang", "", region.China, "aliyun"},
		{"golang", "auto", region.Unknown, "official"},
		{"python", "auto", region.China, "npmmirror"},
		{"python", "", region.Abroad, "official"},
		{"openjdk", "auto", region.China, "tuna-adoptium"},
		{"openjdk", "auto", region.Abroad, "official"},
		{"php", "auto", region.China, "repo"},
		{"nodejs", "tuna", region.Abroad, "tuna"},
	}
	for _, tc := range cases {
		if got := runtimeSourceForRegion(tc.lang, tc.source, tc.code); got != tc.want {
			t.Errorf("runtimeSourceForRegion(%q,%q,%q) = %q, want %q", tc.lang, tc.source, tc.code, got, tc.want)
		}
	}
}

func TestRuntimeAptAndThirdPartySourcesFollowRegion(t *testing.T) {
	if got := runtimeAptOptions(region.China); got.DebianMirror != aptrepo.DefaultDebianMirror || got.UbuntuMirror != aptrepo.DefaultUbuntuMirror {
		t.Fatalf("China apt options = %+v", got)
	}
	if got := runtimeAptOptions(region.Abroad); got.DebianMirror != "" || got.UbuntuMirror != "" {
		t.Fatalf("overseas apt options should select official repositories: %+v", got)
	}
	if got := strings.Join(phpRepoBases(region.China), " "); !strings.Contains(got, "mirrors.ustc.edu.cn/sury/php") || !strings.Contains(got, "packages.sury.org/php") {
		t.Fatalf("China Sury candidates should mirror first and retain official fallback: %s", got)
	}
	if got := phpRepoBases(region.Abroad); len(got) != 1 || got[0] != "https://packages.sury.org/php" {
		t.Fatalf("overseas Sury candidates = %v", got)
	}
	if got := remiReleaseInstallCommand(region.Abroad, "9"); strings.Contains(got, "mirrors.tuna") || !strings.Contains(got, "rpms.remirepo.net") {
		t.Fatalf("overseas Remi source should use official host only: %s", got)
	}
	if got := remiReleaseInstallCommand(region.China, "9"); !strings.Contains(got, "mirrors.tuna") || !strings.Contains(got, "rpms.remirepo.net") {
		t.Fatalf("China Remi source should include mirror and fallback: %s", got)
	}
}

func TestOpenJDKOfficialSourceURL(t *testing.T) {
	got, err := resolveOpenJDK("21.0.5+11", "official", "amd64", "x64")
	if err != nil {
		t.Fatal(err)
	}
	want := "https://api.adoptium.net/v3/binary/version/jdk-21.0.5+11/linux/x64/jdk/hotspot/normal/eclipse"
	if got != want {
		t.Fatalf("official OpenJDK URL = %q, want %q", got, want)
	}
}
