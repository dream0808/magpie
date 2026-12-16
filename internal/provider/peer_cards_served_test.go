package provider

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// #10444: the cards another magpie reads for the tray's "account in use"
// carry LastServedAt for each local account, as the quota report does, so
// the tray follows the account that answered last.
func TestPeerCardsCarryLastServed(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	now := time.Now().Truncate(time.Second)
	at := now.Add(-5 * time.Minute)
	NoteServed(Provider{ID: "codex", Account: &Account{Agent: "codex", User: "a@example.com"}}, at)
	c := &subscriptionUsageCache
	c.Lock()
	keep, keepAt := c.data, c.at
	c.data = []SubscriptionQuota{
		{Provider: "codex", Name: "Codex", User: "a@example.com", Windows: []QuotaWindow{{Name: "5 hours", Used: 10}}},
		{Provider: "codex", Name: "Codex", User: "b@example.com", Windows: []QuotaWindow{{Name: "5 hours", Used: 90}}},
	}
	c.at = now
	c.Unlock()
	t.Cleanup(func() {
		c.Lock()
		c.data, c.at = keep, keepAt
		c.Unlock()
	})

	cs := PeerCards(now)
	a := cardOf(cs, "codex", "a@example.com")
	if a == nil || a.LastServedAt == nil || !a.LastServedAt.Equal(at.UTC()) {
		t.Fatalf("the account that answered: %+v", a)
	}
	if b := cardOf(cs, "codex", "b@example.com"); b == nil || b.LastServedAt != nil {
		t.Fatalf("the account that didn't: %+v", b)
	}
	raw, _ := json.Marshal(cs)
	if !strings.Contains(string(raw), `"lastServedAt"`) {
		t.Fatalf("the cards told another magpie lack lastServedAt: %s", raw)
	}
}
