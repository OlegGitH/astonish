package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/gorilla/mux"

	"github.com/SAP/astonish/pkg/store"
)

func TestBeginSkillValidationLifecycle(t *testing.T) {
	resetSkillValidationRateLimit(t)

	finish, ok := beginSkillValidation("general", "team", "pr-review")
	if !ok {
		t.Fatal("first validation must be allowed")
	}
	if _, ok := beginSkillValidation("general", "team", "pr-review"); ok {
		t.Fatal("a second validation must wait while the first is running")
	}
	if _, ok := beginSkillValidation("general", "", "pr-review"); ok {
		t.Fatal("the default scope is team and must share the reservation")
	}
	if _, ok := beginSkillValidation("research", "team", "pr-review"); !ok {
		t.Fatal("the same skill name in another team must not be blocked")
	}

	finish(false)
	finish, ok = beginSkillValidation("general", "team", "pr-review")
	if !ok {
		t.Fatal("a failed validation must be retryable at once")
	}

	finish(true)
	finish(true) // later calls have no effect
	if _, ok := beginSkillValidation("general", "team", "pr-review"); ok {
		t.Fatal("a successful validation must start the cooldown")
	}
}

func TestBeginSkillValidationAllowsOneConcurrentCaller(t *testing.T) {
	resetSkillValidationRateLimit(t)
	const callers = 32
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		allowed int
		start   = make(chan struct{})
	)
	for range callers {
		wg.Go(func() {
			<-start
			if finish, ok := beginSkillValidation("general", "team", "pr-review"); ok {
				mu.Lock()
				allowed++
				mu.Unlock()
				finish(true)
			}
		})
	}
	close(start)
	wg.Wait()
	if allowed != 1 {
		t.Fatalf("%d concurrent callers were allowed, want 1", allowed)
	}
}

// blockingValidationLLM holds a validation open until release is closed.
type blockingValidationLLM struct {
	entered chan struct{}
	release chan struct{}
}

func (l blockingValidationLLM) EvaluateText(ctx context.Context, _ string) (string, error) {
	l.entered <- struct{}{}
	select {
	case <-l.release:
		return "[]", nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func TestValidateSkillHandlerRejectsConcurrentValidation(t *testing.T) {
	resetSkillValidationRateLimit(t)
	llm := blockingValidationLLM{entered: make(chan struct{}, 1), release: make(chan struct{})}
	withSkillValidationLLM(t, llm)

	teamSkills := &apiSkillStore{skills: []store.Skill{{
		Name: "pr-review", Content: "---\nname: pr-review\ndescription: Review pull requests\n---\nReview the changes.",
	}}}
	svc := &store.Services{Mode: store.ModePlatform, TeamSkills: teamSkills}
	request := func() *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/api/skills/pr-review/validate?scope=team", nil)
		r = mux.SetURLVars(r, map[string]string{"name": "pr-review"})
		ctx := store.WithServices(r.Context(), svc)
		ctx = WithPlatformUser(ctx, &PlatformUser{ID: "team-admin", Role: "admin"})
		return r.WithContext(ctx)
	}

	first := httptest.NewRecorder()
	var running sync.WaitGroup
	running.Go(func() { ValidateSkillHandler(first, request()) })
	t.Cleanup(func() {
		select {
		case <-llm.release:
		default:
			close(llm.release)
		}
		running.Wait()
	})
	<-llm.entered

	second := httptest.NewRecorder()
	ValidateSkillHandler(second, request())
	if second.Code != http.StatusTooManyRequests {
		t.Fatalf("concurrent status = %d, want %d: %s", second.Code, http.StatusTooManyRequests, second.Body.String())
	}

	close(llm.release)
	running.Wait()
	if first.Code != http.StatusOK {
		t.Fatalf("first status = %d, want %d: %s", first.Code, http.StatusOK, first.Body.String())
	}
}
