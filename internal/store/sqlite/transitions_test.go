package sqlite

import (
	"context"
	"sync"
	"testing"

	"github.com/albetnov/dyad/internal/attachment"
	"github.com/albetnov/dyad/internal/question"
	"github.com/albetnov/dyad/internal/release"
)

func TestTransitionRollbackOnWriteFailure(t *testing.T) {
	ctx := context.Background()
	t.Run("question", func(t *testing.T) {
		db := openTestDB(t)
		repo := NewQuestionRepository(db.Gorm)
		q := createTestQuestionRecord(t, repo, question.Question{ProjectID: 1, Question: "Choose"})
		if err := db.Gorm.Exec(`CREATE TRIGGER fail_resolution BEFORE UPDATE ON questions BEGIN SELECT RAISE(ABORT, 'injected'); END`).Error; err != nil {
			t.Fatal(err)
		}
		svc := question.NewService(repo, nil, nil, nil, nil)
		if _, err := svc.Resolve(ctx, question.ResolveInput{QuestionID: q.ID, Decision: "Choice"}); err == nil {
			t.Fatal("expected failure")
		}
		got, err := repo.Get(ctx, q.ID)
		if err != nil || got.Status != question.StatusOpen || got.ResolutionDecisionID != nil {
			t.Fatalf("question = %+v, %v", got, err)
		}
		var count int64
		if err := db.Gorm.Model(&decisionRow{}).Count(&count).Error; err != nil || count != 0 {
			t.Fatalf("decisions = %d, %v", count, err)
		}
	})
	t.Run("release", func(t *testing.T) {
		db := openTestDB(t)
		repo := NewReleaseRepository(db.Gorm)
		item := createTestRelease(t, repo, release.Release{ProjectID: 1, Name: "R", VersionTag: "v1"})
		if err := db.Gorm.Exec(`CREATE TRIGGER fail_cut BEFORE UPDATE ON releases BEGIN SELECT RAISE(ABORT, 'injected'); END`).Error; err != nil {
			t.Fatal(err)
		}
		svc := release.NewService(repo, nil, nil)
		commit := "abc"
		if _, err := svc.Cut(ctx, release.CutInput{ReleaseID: item.ID, GitCommit: &commit}); err == nil {
			t.Fatal("expected failure")
		}
		got, err := repo.Get(ctx, item.ID)
		if err != nil || got.Status != release.StatusPlanned || got.GitCommit != "" || got.CutAt != nil {
			t.Fatalf("release = %+v, %v", got, err)
		}
	})
	t.Run("attachment", func(t *testing.T) {
		db := openTestDB(t)
		repo := NewAttachmentRepository(db.Gorm)
		a := createTestAttachment(t, repo, attachment.Attachment{ProjectID: 1, Filename: "a", Path: "/tmp/a"}, "")
		b := createTestAttachment(t, repo, attachment.Attachment{ProjectID: 1, Filename: "b", Path: "/tmp/b"}, "")
		if err := db.Gorm.Exec(`CREATE TRIGGER fail_link BEFORE UPDATE ON attachments BEGIN SELECT RAISE(ABORT, 'injected'); END`).Error; err != nil {
			t.Fatal(err)
		}
		svc := attachment.NewService(repo, nil, nil, t.TempDir())
		if _, err := svc.Supersede(ctx, a.ID, b.ID); err == nil {
			t.Fatal("expected failure")
		}
		got, err := repo.Get(ctx, a.ID)
		if err != nil || got.SupersededByID != nil {
			t.Fatalf("attachment = %+v, %v", got, err)
		}
	})
}

func TestConcurrentCompoundTransitions(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	qr := NewQuestionRepository(db.Gorm)
	q := createTestQuestionRecord(t, qr, question.Question{ProjectID: 1, Question: "Choose"})
	qs := question.NewService(qr, nil, nil, nil, nil)
	rr := NewReleaseRepository(db.Gorm)
	rel := createTestRelease(t, rr, release.Release{ProjectID: 1, Name: "R", VersionTag: "v1"})
	rs := release.NewService(rr, nil, nil)
	ar := NewAttachmentRepository(db.Gorm)
	a := createTestAttachment(t, ar, attachment.Attachment{ProjectID: 1, Filename: "a", Path: "/tmp/a"}, "")
	b := createTestAttachment(t, ar, attachment.Attachment{ProjectID: 1, Filename: "b", Path: "/tmp/b"}, "")
	c := createTestAttachment(t, ar, attachment.Attachment{ProjectID: 1, Filename: "c", Path: "/tmp/c"}, "")
	as := attachment.NewService(ar, nil, nil, t.TempDir())
	race := func(fn func(int) error) {
		t.Helper()
		var wg sync.WaitGroup
		errs := make([]error, 2)
		for i := range errs {
			wg.Add(1)
			go func(i int) { defer wg.Done(); errs[i] = fn(i) }(i)
		}
		wg.Wait()
		if (errs[0] == nil) == (errs[1] == nil) {
			t.Fatalf("expected one success: %v", errs)
		}
	}
	race(func(i int) error {
		_, err := qs.Resolve(ctx, question.ResolveInput{QuestionID: q.ID, Decision: "choice"})
		return err
	})
	var count int64
	if err := db.Gorm.Model(&decisionRow{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("decisions = %d, %v", count, err)
	}
	race(func(i int) error { _, err := rs.Cut(ctx, release.CutInput{ReleaseID: rel.ID}); return err })
	race(func(i int) error {
		id := b.ID
		if i == 1 {
			id = c.ID
		}
		_, err := as.Supersede(ctx, a.ID, id)
		return err
	})
	got, err := ar.Get(ctx, a.ID)
	if err != nil || got.SupersededByID == nil || (*got.SupersededByID != b.ID && *got.SupersededByID != c.ID) {
		t.Fatalf("attachment = %+v, %v", got, err)
	}
}
