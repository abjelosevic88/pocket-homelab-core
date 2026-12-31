package sdk

import (
	"strings"
	"testing"
)

func TestNewMeetingURL(t *testing.T) {
	if u := NewMeetingURL("", "standup"); u != "" {
		t.Fatalf("empty base should fail, got %q", u)
	}
	if u := NewMeetingURL("javascript:alert(1)", "standup"); u != "" {
		t.Fatalf("bad scheme should fail, got %q", u)
	}
	a := NewMeetingURL("https://meeting.apolyx.com/", "Team Sync!")
	b := NewMeetingURL("https://meeting.apolyx.com", "Team Sync!")
	if !strings.HasPrefix(a, "https://meeting.apolyx.com/team-sync-") {
		t.Fatalf("unexpected prefix: %q", a)
	}
	if a == b {
		t.Fatalf("expected distinct random rooms, both %q", a)
	}
	slug := strings.TrimPrefix(a, "https://meeting.apolyx.com/team-sync-")
	if len(slug) != 26 {
		t.Fatalf("want 26 base32 chars (128 bits), got %d (%q)", len(slug), slug)
	}
	plain := NewMeetingURL("https://meeting.apolyx.com/rooms/", "")
	if !strings.HasPrefix(plain, "https://meeting.apolyx.com/rooms/") || len(strings.TrimPrefix(plain, "https://meeting.apolyx.com/rooms/")) != 26 {
		t.Fatalf("unexpected plain url: %q", plain)
	}
}
