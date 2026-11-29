package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"ai_health/internal/dto/request"
	"ai_health/internal/dto/response"
	"ai_health/internal/model/entity"
	"ai_health/internal/pkg/errcode"
	"ai_health/internal/repository"
)

func TestNonLowSportRiskNeverBuildsConfirmablePlan(t *testing.T) {
	svc := &SportService{}
	for _, level := range []SportRiskLevel{SportRiskHigh, SportRiskMedium, SportRiskUnknown} {
		plan, _, _, err := svc.buildAdviceContent(context.Background(), &SportAnalysis{RiskLevel: level})
		if err != nil {
			t.Fatalf("risk %s: %v", level, err)
		}
		if len(plan) != 0 {
			t.Fatalf("risk %s unexpectedly produced %d plan items", level, len(plan))
		}
	}
}

func TestSportDraftTerminalStates(t *testing.T) {
	if entity.SportDraftPending == entity.SportDraftConfirmed ||
		entity.SportDraftPending == entity.SportDraftDiscarded ||
		entity.SportDraftPending == entity.SportDraftExpired {
		t.Fatal("pending must be distinct from terminal states")
	}
}

func TestDraftMutationErrorMapping(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want error
	}{
		{name: "missing draft", err: repository.ErrSportDraftNotFound, want: errcode.ErrSportRecommendationNotFound},
		{name: "invalid state", err: repository.ErrSportDraftNotActionable, want: errcode.ErrInvalidParam},
		{name: "storage failure", err: errors.New("commit failed"), want: errcode.ErrInternal},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := mapSportDraftMutationError(tt.err)
			if !errors.Is(got, tt.want) {
				t.Fatalf("mapped error = %v, want errors.Is(_, %v)", got, tt.want)
			}
		})
	}
}

type sportDraftFakeRepo struct {
	created        []*entity.SportRecommendationDraft
	readUID        uint64
	readID         uint64
	confirmUID     uint64
	confirmID      uint64
	discardUID     uint64
	discardID      uint64
	draft          *entity.SportRecommendationDraft
	recommendation *entity.SportRecommendation
	err            error
}

func (f *sportDraftFakeRepo) CreateRecommendationDraft(_ context.Context, draft *entity.SportRecommendationDraft) error {
	f.created = append(f.created, draft)
	draft.ID = uint64(len(f.created))
	return f.err
}

func (f *sportDraftFakeRepo) GetRecommendationDraft(_ context.Context, uid, id uint64) (*entity.SportRecommendationDraft, error) {
	f.readUID, f.readID = uid, id
	return f.draft, f.err
}

func (f *sportDraftFakeRepo) ConfirmRecommendationDraft(_ context.Context, uid, id uint64, _ time.Time) (*entity.SportRecommendation, error) {
	f.confirmUID, f.confirmID = uid, id
	return f.recommendation, f.err
}

func (f *sportDraftFakeRepo) DiscardRecommendationDraft(_ context.Context, uid, id uint64, _ time.Time) (*entity.SportRecommendationDraft, error) {
	f.discardUID, f.discardID = uid, id
	return f.draft, f.err
}

func TestPersistSportRecommendationDraftRiskBranches(t *testing.T) {
	now := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	cfg := &entity.SportUserConfig{ID: 9, Goal: entity.SportGoalGeneralHealth, Experience: entity.SportExperienceBeginner, WeeklyTarget: 3, SessionMinutes: 20}
	tests := []struct {
		name       string
		level      SportRiskLevel
		medical    bool
		wantCreate bool
	}{
		{name: "low", level: SportRiskLow, wantCreate: true},
		{name: "high", level: SportRiskHigh},
		{name: "medium", level: SportRiskMedium},
		{name: "unknown", level: SportRiskUnknown},
		{name: "medical evaluation", level: SportRiskLow, medical: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &sportDraftFakeRepo{}
			analysis := &SportAnalysis{RiskLevel: tt.level, SeekMedicalAttention: tt.medical}
			draft, err := persistSportRecommendationDraft(context.Background(), repo, 41, cfg, analysis, "summary", []response.SportPlanItem{}, nil, nil, now)
			if err != nil {
				t.Fatalf("persistSportRecommendationDraft() error = %v", err)
			}
			if tt.wantCreate {
				if len(repo.created) != 1 || draft == nil {
					t.Fatalf("created %d drafts, draft=%v; want one draft", len(repo.created), draft)
				}
				if draft.UserID != 41 || draft.Status != entity.SportDraftPending || !draft.ExpiresAt.Equal(now.Add(24*time.Hour)) {
					t.Fatalf("draft ownership/state/TTL incorrect: %+v", draft)
				}
				if draft.RiskLevel != 1 || draft.SeekMedicalAttention {
					t.Fatalf("confirmable draft has unsafe risk metadata: %+v", draft)
				}
			} else if len(repo.created) != 0 || draft != nil {
				t.Fatalf("unsafe branch created a draft: count=%d draft=%+v", len(repo.created), draft)
			}
		})
	}
}

func TestPersistSportRecommendationDraftReturnsRepositoryFailure(t *testing.T) {
	wantErr := errors.New("draft insert failed")
	repo := &sportDraftFakeRepo{err: wantErr}
	cfg := &entity.SportUserConfig{ID: 9}
	analysis := &SportAnalysis{RiskLevel: SportRiskLow}
	draft, err := persistSportRecommendationDraft(context.Background(), repo, 41, cfg, analysis, "summary", nil, nil, nil, time.Now().UTC())
	if draft != nil || !errors.Is(err, wantErr) {
		t.Fatalf("failed draft insert returned draft=%+v err=%v, want no draft and original error", draft, err)
	}
	if len(repo.created) != 1 {
		t.Fatalf("repository CreateRecommendationDraft calls = %d, want 1", len(repo.created))
	}
}

func TestSportDraftLifecyclePassesAuthenticatedOwnerToRepository(t *testing.T) {
	ctx := context.Background()
	repo := &sportDraftFakeRepo{
		draft:          &entity.SportRecommendationDraft{ID: 17, UserID: 41, Status: entity.SportDraftPending},
		recommendation: &entity.SportRecommendation{ID: 23, UserID: 41, SourceDraftID: ptrUint64(17)},
	}
	if _, err := getSportRecommendationDraft(ctx, repo, 41, 17); err != nil || repo.readUID != 41 || repo.readID != 17 {
		t.Fatalf("get did not forward owner/id: uid=%d id=%d err=%v", repo.readUID, repo.readID, err)
	}
	if _, err := confirmSportRecommendationDraft(ctx, repo, 41, 17, time.Now()); err != nil || repo.confirmUID != 41 || repo.confirmID != 17 {
		t.Fatalf("confirm did not forward owner/id: uid=%d id=%d err=%v", repo.confirmUID, repo.confirmID, err)
	}
	if _, err := discardSportRecommendationDraft(ctx, repo, 41, 17, time.Now()); err != nil || repo.discardUID != 41 || repo.discardID != 17 {
		t.Fatalf("discard did not forward owner/id: uid=%d id=%d err=%v", repo.discardUID, repo.discardID, err)
	}
}

func TestDraftEndpointsRejectMissingAuthenticatedUID(t *testing.T) {
	svc := &SportService{}
	if _, err := svc.GetRecommendationDraft(context.Background(), 0, 17); !errors.Is(err, errcode.ErrUnauthorized) {
		t.Fatalf("get with uid=0 error = %v, want unauthorized", err)
	}
	if _, err := svc.ConfirmRecommendationDraft(context.Background(), 0, 17); !errors.Is(err, errcode.ErrUnauthorized) {
		t.Fatalf("confirm with uid=0 error = %v, want unauthorized", err)
	}
	if _, err := svc.DiscardRecommendationDraft(context.Background(), 0, 17); !errors.Is(err, errcode.ErrUnauthorized) {
		t.Fatalf("discard with uid=0 error = %v, want unauthorized", err)
	}
}

func TestSportRecommendationRequestRejectsClientOwnedFields(t *testing.T) {
	fields := []struct {
		name string
		want string
	}{
		{name: "id", want: "id"}, {name: "userId", want: "userId"}, {name: "user_id", want: "user_id"},
		{name: "generatedAt", want: "generatedAt"}, {name: "generated_at", want: "generated_at"},
		{name: "riskLevel", want: "riskLevel"}, {name: "healthSnapshot", want: "healthSnapshot"},
		{name: "status"},
	}
	for _, field := range fields {
		t.Run(field.name, func(t *testing.T) {
			body, _ := json.Marshal(map[string]any{field.name: "injected"})
			var req request.SportRecommendationCreateReq
			if err := json.Unmarshal(body, &req); err != nil {
				t.Fatalf("unmarshal request: %v", err)
			}
			if got := req.ProtectedField(); got != field.want {
				t.Fatalf("ProtectedField() = %q, want %q", got, field.want)
			}
		})
	}
}

func ptrUint64(v uint64) *uint64 { return &v }
