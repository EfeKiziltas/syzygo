package main

import "testing"

func TestLaunchOptions(t *testing.T) {
	for _, tc := range []struct {
		args    []string
		want    launch
		invalid bool
	}{
		{nil, launch{}, false},
		{[]string{"test.json"}, launch{path: "test.json"}, false},
		{[]string{"--autoplay"}, launch{autoplay: true}, false},
		{[]string{"--check"}, launch{check: true}, false},
		{[]string{"--trial", "My Trial"}, launch{trialDir: "My Trial"}, false},
		{[]string{"--trial"}, launch{}, true},
		{[]string{"--trial", ""}, launch{}, true},
		{[]string{"--trial", "--autoplay"}, launch{}, true},
		{[]string{"--trial", "--check-audio"}, launch{}, true},
		{[]string{"--trial", "trial", "my pattern.json"}, launch{}, true},
		{[]string{"--autoplay", "--trial", "trial"}, launch{}, true},
		{[]string{"--version"}, launch{version: true}, false},
		{[]string{"--version", "test.json"}, launch{}, true},
		{[]string{"--version", "--check-audio"}, launch{}, true},
		{[]string{"--check-audio"}, launch{audioCheck: true}, false},
		{[]string{"--check-audio", "test.json"}, launch{}, true},
		{[]string{"--check", "--check-audio"}, launch{}, true},
		{[]string{"--autoplay", "--check-audio"}, launch{}, true},
		{[]string{"--check", "pattern.json"}, launch{}, true},
		{[]string{"--autoplay", "--check"}, launch{}, true},
		{[]string{"--autoplay", "my pattern.json"}, launch{path: "my pattern.json", autoplay: true}, false},
		{[]string{"--autoplay", "--autoplay"}, launch{}, true},
		{[]string{"a.json", "b.json"}, launch{}, true},
		{[]string{"--auto"}, launch{}, true},
	} {
		got, err := parseArgs(tc.args)
		if (err != nil) != tc.invalid || got != tc.want {
			t.Fatal(tc.args, got, err)
		}
	}
}
