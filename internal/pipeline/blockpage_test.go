package pipeline

import (
	"os"
	"strings"
	"testing"
)

func TestIsBlockPage(t *testing.T) {
	body, err := os.ReadFile("testdata/waf_block_icici.html") // ICICI careers, 2 Dec 2026
	if err != nil {
		t.Fatal(err)
	}
	if !IsBlockPage(body) {
		t.Error("ICICI's firewall page not recognised")
	}
	if !IsBlockPage([]byte("<html><head><title>Request Rejected</title></head><body>The requested URL was rejected. Please consult with your administrator.<br><br>Your support ID is: 123</body></html>")) {
		t.Error("F5 ASM page not recognised")
	}
	big := "<html>" + strings.Repeat("<p>Careers at Acme</p>", 400) + "the incident ID is: 1</html>"
	if IsBlockPage([]byte(big)) {
		t.Error("a full page that mentions an incident id is not a block page")
	}
	if IsBlockPage([]byte("<html><body><h1>Backend Engineer</h1></body></html>")) {
		t.Error("an ordinary page is not a block page")
	}
}

func TestIsBotCheck(t *testing.T) {
	for reason, want := range map[string]bool{
		"site refused the crawler (" + botCheck202 + ")":      true,
		"site refused the crawler (" + botCheckFirewall + ")": true,
		"site refused the crawler (http 403)":                 false,
		"disallowed by robots.txt":                            false,
	} {
		if IsBotCheck(reason) != want {
			t.Errorf("IsBotCheck(%q) = %v", reason, !want)
		}
	}
}
