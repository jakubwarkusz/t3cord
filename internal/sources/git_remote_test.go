package sources_test

import (
	"testing"

	"github.com/jakubwarkusz/t3cord/internal/sources"
)

func TestNormalizeGitHubRemoteURL(t *testing.T) {
	t.Parallel()

	cases := []struct {
		in   string
		want string
	}{
		{"git@github.com:jakubwarkusz/t3cord.git", "https://github.com/jakubwarkusz/t3cord"},
		{"https://github.com/jakubwarkusz/t3cord.git\n", "https://github.com/jakubwarkusz/t3cord"},
		{"https://github.com/jakubwarkusz/t3cord/", "https://github.com/jakubwarkusz/t3cord"},
		{"git@gitlab.com:user/repo.git", ""},
		{"", ""},
	}

	for _, tc := range cases {
		if got := sources.NormalizeGitHubRemoteURL(tc.in); got != tc.want {
			t.Errorf("NormalizeGitHubRemoteURL(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
