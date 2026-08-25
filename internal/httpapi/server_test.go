package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/11DingKing/lushan-yougoods-chain-go/internal/apperror"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/clock"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/domain"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/middleware"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/service"
	"github.com/11DingKing/lushan-yougoods-chain-go/internal/storage/sqlite"
)

type apiFixture struct {
	handler http.Handler
	auth    *service.AuthService
	store   *sqlite.Store
}

func newAPIFixture(t *testing.T) *apiFixture {
	t.Helper()
	store, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "http.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	fixed := clock.NewFixed(time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC))
	deps := service.Dependencies{Store: store, Clock: fixed}
	auth, _ := service.NewAuth(deps, time.Hour)
	admission, _ := service.NewAdmission(deps)
	grants, _ := service.NewGrants(deps)
	batches, _ := service.NewBatches(deps)
	custody, _ := service.NewCustody(deps)
	sales, _ := service.NewSales(deps)
	quality, _ := service.NewQuality(deps, 3)
	settlements, _ := service.NewSettlements(deps)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := New(Services{Auth: auth, Admission: admission, Grants: grants, Batches: batches, Custody: custody, Sales: sales, Quality: quality, Settlements: settlements}, store, logger)
	return &apiFixture{handler: handler, auth: auth, store: store}
}

func (f *apiFixture) userToken(t *testing.T, role domain.Role, suffix string) string {
	t.Helper()
	email := suffix + "@example.test"
	password := "long-password-" + suffix
	if _, err := f.auth.Register(context.Background(), service.RegisterUser{Email: email, DisplayName: suffix, Password: password, Role: role}); err != nil {
		t.Fatal(err)
	}
	result, err := f.auth.Login(context.Background(), email, password, "fixture-login-"+suffix)
	if err != nil {
		t.Fatal(err)
	}
	return result.Token
}

func request(t *testing.T, handler http.Handler, method, path, token, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	return recorder
}

func decodeEnvelope(t *testing.T, recorder *httptest.ResponseRecorder) envelope {
	t.Helper()
	var value envelope
	if err := json.Unmarshal(recorder.Body.Bytes(), &value); err != nil {
		t.Fatalf("decode response %q: %v", recorder.Body.String(), err)
	}
	return value
}

func TestHealthAndReadyExposeDependencyState(t *testing.T) {
	fixture := newAPIFixture(t)
	for _, path := range []string{"/health/live", "/health/ready"} {
		recorder := request(t, fixture.handler, http.MethodGet, path, "", "", nil)
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s status = %d body=%s", path, recorder.Code, recorder.Body.String())
		}
		if recorder.Header().Get("X-Request-ID") == "" {
			t.Fatalf("%s omitted request ID", path)
		}
	}
	if err := fixture.store.Close(); err != nil {
		t.Fatal(err)
	}
	recorder := request(t, fixture.handler, http.MethodGet, "/health/ready", "", "", map[string]string{"X-Request-ID": "ready-down"})
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("closed readiness status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	response := decodeEnvelope(t, recorder)
	if response.Error == nil || response.Error.Code != apperror.CodeUnavailable || response.Error.RequestID != "ready-down" {
		t.Fatalf("readiness error = %+v", response.Error)
	}
}

func TestLoginReturnsRevocableBearerSession(t *testing.T) {
	fixture := newAPIFixture(t)
	email := "login@example.test"
	password := "long-password-login"
	if _, err := fixture.auth.Register(context.Background(), service.RegisterUser{Email: email, DisplayName: "Login User", Password: password, Role: domain.RoleStore}); err != nil {
		t.Fatal(err)
	}
	body := `{"email":"login@example.test","password":"long-password-login"}`
	recorder := request(t, fixture.handler, http.MethodPost, "/v1/login", "", body, map[string]string{"X-Request-ID": "login-request"})
	if recorder.Code != http.StatusOK {
		t.Fatalf("login status = %d body=%s", recorder.Code, recorder.Body.String())
	}
	var parsed struct {
		Data service.LoginResult `json:"data"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.Data.Token == "" || parsed.Data.User.Role != domain.RoleStore {
		t.Fatalf("login result = %+v", parsed.Data)
	}
	logout := request(t, fixture.handler, http.MethodPost, "/v1/logout", parsed.Data.Token, "", map[string]string{"X-Request-ID": "logout-request"})
	if logout.Code != http.StatusNoContent {
		t.Fatalf("logout status = %d body=%s", logout.Code, logout.Body.String())
	}
	again := request(t, fixture.handler, http.MethodPost, "/v1/logout", parsed.Data.Token, "", nil)
	if again.Code != http.StatusUnauthorized {
		t.Fatalf("revoked status = %d body=%s", again.Code, again.Body.String())
	}
}

func TestProtectedEndpointRequiresBearerAndMapsRoleFailure(t *testing.T) {
	fixture := newAPIFixture(t)
	unauthorized := request(t, fixture.handler, http.MethodGet, "/v1/producers", "", "", map[string]string{"X-Request-ID": "missing-auth"})
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("missing auth status = %d body=%s", unauthorized.Code, unauthorized.Body.String())
	}
	response := decodeEnvelope(t, unauthorized)
	if response.Error == nil || response.Error.RequestID != "missing-auth" {
		t.Fatalf("missing auth response = %+v", response.Error)
	}
	producerToken := fixture.userToken(t, domain.RoleProducer, "forbidden-producer")
	forbidden := request(t, fixture.handler, http.MethodGet, "/v1/producers", producerToken, "", nil)
	if forbidden.Code != http.StatusForbidden {
		t.Fatalf("role status = %d body=%s", forbidden.Code, forbidden.Body.String())
	}
}

func TestRequestDecoderRejectsUnknownAndTrailingJSON(t *testing.T) {
	fixture := newAPIFixture(t)
	token := fixture.userToken(t, domain.RoleProducer, "decode-producer")
	cases := []string{
		`{"name":"Tea","kind":"tea","qualification_ref":"Q","unknown":true}`,
		`{"name":"Tea","kind":"tea","qualification_ref":"Q"}{"extra":true}`,
		`not-json`,
	}
	for _, body := range cases {
		recorder := request(t, fixture.handler, http.MethodPost, "/v1/producers", token, body, nil)
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("body %q status = %d response=%s", body, recorder.Code, recorder.Body.String())
		}
		response := decodeEnvelope(t, recorder)
		if response.Error == nil || response.Error.Code != apperror.CodeValidation {
			t.Fatalf("body %q error = %+v", body, response.Error)
		}
	}
}

func TestProducerHTTPWorkflowCarriesPaginationAndConflicts(t *testing.T) {
	fixture := newAPIFixture(t)
	producerToken := fixture.userToken(t, domain.RoleProducer, "http-owner")
	inspectorToken := fixture.userToken(t, domain.RoleInspector, "http-inspector")
	createdRecorder := request(t, fixture.handler, http.MethodPost, "/v1/producers", producerToken, `{"name":"庐山茶园","kind":"tea","qualification_ref":"HTTP-Q"}`, map[string]string{"X-Request-ID": "submit-http"})
	if createdRecorder.Code != http.StatusCreated {
		t.Fatalf("create status = %d body=%s", createdRecorder.Code, createdRecorder.Body.String())
	}
	var created struct {
		Data domain.Producer `json:"data"`
	}
	if err := json.Unmarshal(createdRecorder.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	reviewBody := bytes.NewBufferString(`{"version":1,"approved":true}`).String()
	reviewed := request(t, fixture.handler, http.MethodPost, "/v1/producers/"+strconvFormat(created.Data.ID)+"/review", inspectorToken, reviewBody, nil)
	if reviewed.Code != http.StatusOK {
		t.Fatalf("review status = %d body=%s", reviewed.Code, reviewed.Body.String())
	}
	stale := request(t, fixture.handler, http.MethodPost, "/v1/producers/"+strconvFormat(created.Data.ID)+"/review", inspectorToken, reviewBody, nil)
	if stale.Code != http.StatusConflict {
		t.Fatalf("stale review status = %d body=%s", stale.Code, stale.Body.String())
	}
	listed := request(t, fixture.handler, http.MethodGet, "/v1/producers?state=approved&limit=1&offset=0", inspectorToken, "", nil)
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), `"total":1`) {
		t.Fatalf("list status = %d body=%s", listed.Code, listed.Body.String())
	}
}

func TestPanicRecoveryReturnsStableShapeWithoutDetails(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	panicHandler := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("sensitive internal detail") })
	handler := middleware.RequestIDs(middleware.Recover(logger, panicHandler))
	recorder := request(t, handler, http.MethodGet, "/panic", "", "", map[string]string{"X-Request-ID": "panic-request"})
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("panic status = %d", recorder.Code)
	}
	if strings.Contains(recorder.Body.String(), "sensitive") {
		t.Fatalf("panic detail leaked: %s", recorder.Body.String())
	}
}

func strconvFormat(value int64) string {
	return fmt.Sprintf("%d", value)
}
