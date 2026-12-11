package media

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"kicau.cloud/control/internal/apperror"
	core "kicau.cloud/control/internal/core/model"
	"kicau.cloud/control/internal/media/model"
)

type focusBusiness struct {
	Business
	programBusiness
}

func (f focusBusiness) RequestProgramFocus(_ context.Context, arena, run, slot string) (string, error) {
	if slot != "0" {
		return "", apperror.ErrInvalid
	}
	return "a-" + arena + "-e-7-web-focus-" + run + "-" + slot, nil
}

func TestFocusNotificationFollowsSuccessfulActivationOnly(t *testing.T) {
	h := &Handler{UC: focusBusiness{}}
	router := gin.New()
	h.publicProgramRoutes(router)
	key := focusKey{"1", strings.Repeat("a", 32)}
	engine := router.Group("/api/v1/media", func(c *gin.Context) { c.Set("media_engine", core.Record{"arena_id": key.arena}) })
	h.programRoutes(engine)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	wait := func(n int) chan bool {
		ch := make(chan bool, 1)
		go func() {
			w := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(ctx, http.MethodGet, model.LivestreamProgramsPath+"/current/focus-events?run_id="+key.run, nil)
			router.ServeHTTP(w, req)
			var result struct {
				Success bool
				Data    struct{ Changed bool }
			}
			ch <- w.Code == 200 && json.Unmarshal(w.Body.Bytes(), &result) == nil && result.Success && result.Data.Changed
		}()
		for ctx.Err() == nil {
			h.focus.mu.Lock()
			count := len(h.focus.waiting[key])
			h.focus.mu.Unlock()
			if count == n {
				return ch
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatal("missing listener")
		return nil
	}
	a, b := wait(1), wait(2)
	put := func(suffix string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodPut, model.LivestreamProgramsPath+"/1/focus/"+key.run+"/"+suffix, nil))
		return w
	}
	h.focus.notify(focusKey{"2", key.run})
	h.focus.notify(focusKey{"1", strings.Repeat("b", 32)})
	if put("0").Code != 204 || put("1?activate=1").Header().Get("Location") != "" {
		t.Fatal("invalid renewal or rejection")
	}
	h.focus.mu.Lock()
	n := len(h.focus.waiting[key])
	h.focus.mu.Unlock()
	if n != 2 {
		t.Fatal("unexpected signal")
	}
	w := put("0?activate=1")
	if w.Code != 204 || w.Header().Get("Location") != "/live/a-1-e-7-web-focus-"+key.run+"-0/index.m3u8" || !<-a || !<-b {
		t.Fatal("missing activation")
	}
	c := wait(1)
	cancel()
	if <-c || len(h.focus.waiting) != 0 {
		t.Fatal("leaked pending request")
	}
}
