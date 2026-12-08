package main

import "testing"

func TestAppNameLanguages(t *testing.T) {
	for _, tc := range []struct {
		langs []string
		want  string
	}{
		{[]string{"zh-Hans-CN"}, nameHans},
		{[]string{"zh-CN"}, nameHans},
		{[]string{"zh-Hant-TW"}, nameHant},
		{[]string{"zh-TW"}, nameHant},
		{[]string{"zh-HK"}, nameHant},
		{[]string{"zh-MO"}, nameHant},
		{[]string{"en-US"}, nameEn},
		{[]string{"ja-JP"}, nameEn},
		{[]string{"en-US", "zh-Hans-CN"}, nameEn},
		{[]string{"zh-Hans-CN", "en-US"}, nameHans},
		{nil, nameEn},
	} {
		if got := nameForLanguages(tc.langs); got != tc.want {
			t.Errorf("%v: %q, want %q", tc.langs, got, tc.want)
		}
	}
}
