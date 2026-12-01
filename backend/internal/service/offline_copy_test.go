package service

import (
	"strings"
	"testing"
)

func TestOfflineUserFacingCopyDoesNotAdvertiseOnlineService(t *testing.T) {
	copies := []struct {
		name string
		text string
	}{
		{name: "no-evidence refusal", text: offlineNoEvidenceAnswer},
		{name: "emergency notice", text: emergencyNotice},
	}
	for _, copy := range copies {
		for _, retiredTerm := range []string{"DeepSeek", "在线咨询", "在线回答", "在线模式", "在线额度"} {
			if strings.Contains(copy.text, retiredTerm) {
				t.Errorf("%s advertises retired online service with %q", copy.name, retiredTerm)
			}
		}
	}
}
