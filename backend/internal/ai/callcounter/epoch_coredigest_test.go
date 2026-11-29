package callcounter

import (
	"strings"
	"testing"
	"time"
)

// TestValidateRejectsActiveWithoutCompleteInit 覆盖 ACTIVE 的 init 完整性收紧。
func TestValidateRejectsActiveWithoutCompleteInit(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(e *Epoch)
	}{
		{name: "nil init", mutate: func(e *Epoch) { e.Init = nil }},
		{name: "empty operationId", mutate: func(e *Epoch) { e.Init.OperationID = "" }},
		{name: "non uuid operationId", mutate: func(e *Epoch) { e.Init.OperationID = "not-a-uuid" }},
		{name: "empty operator", mutate: func(e *Epoch) { e.Init.Operator = "" }},
		{name: "operator too long", mutate: func(e *Epoch) { e.Init.Operator = strings.Repeat("x", 65) }},
		{name: "authorizedAt not utc", mutate: func(e *Epoch) { e.Init.AuthorizedAt = "2026-01-01T00:30:00+08:00" }},
		{name: "consumed before authorized", mutate: func(e *Epoch) {
			bad := "2025-12-31T00:00:00Z"
			e.Init.ConsumedAt = &bad
		}},
		{name: "initialFloor non zero", mutate: func(e *Epoch) { e.Init.InitialFloor = 1 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := testEpoch(1)
			tt.mutate(e)
			if err := e.Validate(testNow); err == nil {
				t.Fatalf("expected validation error, got nil")
			}
		})
	}
}

// TestValidateAcceptsCompleteActive 确认完整 ACTIVE 仍然合法。
func TestValidateAcceptsCompleteActive(t *testing.T) {
	e := testEpoch(1)
	e.Checksum = mustChecksum(t, e)
	if err := e.Validate(testNow); err != nil {
		t.Fatalf("complete ACTIVE should validate: %v", err)
	}
}

func mustChecksum(t *testing.T, e *Epoch) string {
	t.Helper()
	sum, err := e.ChecksumOf()
	if err != nil {
		t.Fatalf("checksum: %v", err)
	}
	return sum
}

// TestCoreDigestStableAndScoped 覆盖稳定性、六字段敏感性与非投影字段不敏感性。
func TestCoreDigestStableAndScoped(t *testing.T) {
	base := testEpoch(1)
	base.Checksum = mustChecksum(t, base)
	d0, err := base.CoreDigest()
	if err != nil {
		t.Fatalf("CoreDigest: %v", err)
	}
	if len(d0) != 64 || d0 != strings.ToUpper(d0) {
		t.Fatalf("digest must be 64 uppercase hex, got %q", d0)
	}
	again, err := base.CoreDigest()
	if err != nil || again != d0 {
		t.Fatalf("CoreDigest must be stable: %q vs %q (%v)", d0, again, err)
	}

	// 六个投影字段任一变化都必须改变摘要。
	changes := map[string]func(e *Epoch){
		"schemaVersion": func(e *Epoch) { e.SchemaVersion = 2 },
		"epochId":       func(e *Epoch) { e.EpochID = "11111111-1111-4111-8111-111111111111" },
		"writerVersion": func(e *Epoch) { e.WriterVersion = 2; e.V2EffectiveAt = "2026-01-02T00:00:00Z" },
		"createdAt":     func(e *Epoch) { e.CreatedAt = "2026-01-01T00:10:00Z" },
		"operationId":   func(e *Epoch) { e.Init.OperationID = "22222222-2222-4222-8222-222222222222" },
	}
	for name, mutate := range changes {
		e := testEpoch(1)
		mutate(e)
		d, err := e.CoreDigest()
		if name == "schemaVersion" {
			if err == nil {
				t.Fatalf("%s change must be rejected", name)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: unexpected error %v", name, err)
		}
		if d == d0 {
			t.Fatalf("%s change must alter digest", name)
		}
	}

	// 非投影字段不得影响摘要。
	e := testEpoch(1)
	e.State = EpochStateRecoveryRequired
	e.Revision = 99
	e.Floor = 5
	e.Reason = "test"
	e.Export = nil
	d, err := e.CoreDigest()
	if err != nil {
		t.Fatalf("non-projected mutation: %v", err)
	}
	if d != d0 {
		t.Fatalf("non-projected fields must not change digest: %q vs %q", d0, d)
	}

	// 与完整 checksum 相互独立。
	full, err := e.ChecksumOf()
	if err != nil {
		t.Fatalf("checksum: %v", err)
	}
	if full == d0 {
		t.Fatalf("CoreDigest must differ from full checksum")
	}
}

// TestCoreDigestRejectsInvalidCore 覆盖各种非法核心字段。
func TestCoreDigestRejectsInvalidCore(t *testing.T) {
	var nilEpoch *Epoch
	if _, err := nilEpoch.CoreDigest(); err == nil {
		t.Fatal("nil epoch must be rejected")
	}

	tests := []struct {
		name   string
		mutate func(e *Epoch)
	}{
		{name: "bad epochId", mutate: func(e *Epoch) { e.EpochID = "x" }},
		{name: "missing init", mutate: func(e *Epoch) { e.Init = nil }},
		{name: "bad operationId", mutate: func(e *Epoch) { e.Init.OperationID = "x" }},
		{name: "writerVersion 3", mutate: func(e *Epoch) { e.WriterVersion = 3 }},
		{name: "v1 with v2EffectiveAt", mutate: func(e *Epoch) { e.V2EffectiveAt = "2026-01-02T00:00:00Z" }},
		{name: "v2 bad v2EffectiveAt", mutate: func(e *Epoch) { e.WriterVersion = 2; e.V2EffectiveAt = "not-time" }},
		{name: "bad createdAt", mutate: func(e *Epoch) { e.CreatedAt = "not-time" }},
		{name: "bad schemaVersion", mutate: func(e *Epoch) { e.SchemaVersion = 0 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := testEpoch(1)
			tt.mutate(e)
			if _, err := e.CoreDigest(); err == nil {
				t.Fatalf("expected error, got nil digest")
			}
		})
	}
}

// TestCoreDigestDoesNotChangeValidateOrOpenBudget 确认新接口不改变既有授权语义。
func TestCoreDigestDoesNotChangeValidateOrOpenBudget(t *testing.T) {
	e := testEpoch(1)
	e.Checksum = mustChecksum(t, e)
	if _, err := e.CoreDigest(); err != nil {
		t.Fatalf("CoreDigest: %v", err)
	}
	if err := e.Validate(time.Now()); err != nil {
		t.Fatalf("Validate after CoreDigest: %v", err)
	}
	if err := e.RequireServiceable(); err != nil {
		t.Fatalf("RequireServiceable after CoreDigest: %v", err)
	}
}
