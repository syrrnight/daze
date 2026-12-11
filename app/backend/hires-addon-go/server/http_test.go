package server

import (
	"encoding/json"
	"net/http"
	"os"
	"net/http/httptest"
	"strings"

	"github.com/syrrnight/daze/hires-addon/provider"
	"testing"
	"time"

	"github.com/syrrnight/daze/hires-addon/config"
	"github.com/syrrnight/daze/hires-addon/stats"
)

func TestHealthAndReadinessWhenProviderMissing(t *testing.T) {
	settings := config.Defaults()
	h := NewHandler(settings, stats.New(""))
	health := httptest.NewRecorder()
	h.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if health.Code != http.StatusOK { t.Fatalf("health status = %d", health.Code) }
	var body map[string]any
	if err := json.Unmarshal(health.Body.Bytes(), &body); err != nil { t.Fatal(err) }
	if body["status"] != "degraded" { t.Fatalf("health status = %v", body["status"]) }

	ready := httptest.NewRecorder()
	h.ServeHTTP(ready, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if ready.Code != http.StatusServiceUnavailable { t.Fatalf("ready status = %d", ready.Code) }
}

func TestStatsRequiresToken(t *testing.T) {
	settings := config.Defaults()
	settings.StatsToken = "0123456789abcdef"
	h := NewHandler(settings, stats.New(""))
	req := httptest.NewRequest(http.MethodGet, "/stats", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized { t.Fatalf("status = %d", rec.Code) }

	req = httptest.NewRequest(http.MethodGet, "/stats", nil)
	req.Header.Set("X-Stats-Token", settings.StatsToken)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK { t.Fatalf("status = %d", rec.Code) }
}

func TestOnlyGetAndHeadAllowed(t *testing.T) {
	h := NewHandler(config.Defaults(), stats.New(""))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/healthz", nil))
	if rec.Code != http.StatusMethodNotAllowed { t.Fatalf("status = %d", rec.Code) }
}

func TestManifestContractAndHead(t *testing.T) {
	settings := config.Defaults()
	settings.AddonID = "test.addon"
	settings.AddonName = "Test Hi-Res"
	settings.AddonVersion = "2.3.4"
	settings.AllowDownloads = false
	settings.CheckValidLossless = true
	h := NewHandler(settings, stats.New(""))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/manifest.json", nil))
	if rec.Code != http.StatusOK { t.Fatalf("manifest status = %d", rec.Code) }
	var manifest map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &manifest); err != nil { t.Fatal(err) }
	if manifest["id"] != "test.addon" || manifest["name"] != "Test Hi-Res" || manifest["version"] != "2.3.4" {
		t.Fatalf("unexpected manifest identity: %#v", manifest)
	}
	if manifest["allowDownloads"] != float64(0) || manifest["checkValidLossless"] != float64(1) {
		t.Fatalf("unexpected manifest flags: %#v", manifest)
	}
	resources, ok := manifest["resources"].([]any)
	if !ok || len(resources) != 2 || resources[0] != "search" || resources[1] != "stream" {
		t.Fatalf("unexpected resources: %#v", manifest["resources"])
	}

	head := httptest.NewRecorder()
	h.ServeHTTP(head, httptest.NewRequest(http.MethodHead, "/manifest.json", nil))
	if head.Code != http.StatusOK { t.Fatalf("manifest HEAD status = %d", head.Code) }
	if head.Body.Len() != 0 { t.Fatalf("manifest HEAD returned %d body bytes", head.Body.Len()) }
}

func TestDashManifestServedFromShortLivedCache(t *testing.T) {
	settings := config.Defaults()
	h := &Handler{settings: settings, dash: map[string]dashEntry{"0123456789abcdef0123456789abcdef": {content: "<MPD/>", expires: time.Now().Add(time.Minute)}}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, settings.RoutePrefix()+"/dash/0123456789abcdef0123456789abcdef.mpd", nil)
	h.dashManifest(rec, req)
	if rec.Code != http.StatusOK { t.Fatalf("status = %d", rec.Code) }
	if rec.Header().Get("Content-Type") != "application/dash+xml" { t.Fatalf("content type = %q", rec.Header().Get("Content-Type")) }
	if rec.Body.String() != "<MPD/>" { t.Fatalf("body = %q", rec.Body.String()) }
}

func TestTidalAdminDeviceLoginIsProtectedAndPersistsToken(t *testing.T) {
	var polls int
	upstream:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		if err:=r.ParseForm();err!=nil{t.Fatal(err)}
		switch r.URL.Path {
		case "/device_authorization":
			_ = json.NewEncoder(w).Encode(map[string]any{"deviceCode":"private-device-code","userCode":"WXYZ-1234","verificationUri":"https://link.tidal.com","expiresIn":600,"interval":2})
		case "/token":
			polls++
			if polls==1 {w.WriteHeader(http.StatusBadRequest);_,_=w.Write([]byte(`{"error":"authorization_pending"}`));return}
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token":"saved-access","refresh_token":"saved-refresh","expires_in":3600})
		default:http.NotFound(w,r)
		}
	}))
	defer upstream.Close()
	settings:=config.Defaults();settings.AdminPathSecret="admin-secret-123456";settings.TidalAuthBaseURL=upstream.URL;settings.TidalClientID="client";settings.TidalClientSecret="secret";settings.DataDir=t.TempDir()
	h:=&Handler{settings:settings,tidal:provider.NewTidal(settings,upstream.Client()),dash:map[string]dashEntry{}}
	handler:=h.secure(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		if r.URL.Path=="/admin/tidal/device"{h.tidalDeviceStart(w,r)}else{h.tidalDevicePoll(w,r)}
	}))
	unauthorized:=httptest.NewRecorder()
	handler.ServeHTTP(unauthorized,httptest.NewRequest(http.MethodPost,"/admin/tidal/device",nil))
	if unauthorized.Code!=http.StatusUnauthorized{t.Fatalf("unauthorized status = %d",unauthorized.Code)}
	start:=httptest.NewRequest(http.MethodPost,"/admin/tidal/device",nil);start.Header.Set("X-Admin-Token",settings.AdminPathSecret)
	startRec:=httptest.NewRecorder();handler.ServeHTTP(startRec,start)
	if startRec.Code!=http.StatusOK{t.Fatalf("device start status=%d body=%s",startRec.Code,startRec.Body.String())}
	if strings.Contains(startRec.Body.String(),"private-device-code"){t.Fatal("device secret leaked in admin response")}
	poll:=httptest.NewRequest(http.MethodPost,"/admin/tidal/poll",nil);poll.Header.Set("X-Admin-Token",settings.AdminPathSecret)
	pending:=httptest.NewRecorder();handler.ServeHTTP(pending,poll)
	if pending.Code!=http.StatusAccepted{t.Fatalf("pending status=%d",pending.Code)}
	poll=httptest.NewRequest(http.MethodPost,"/admin/tidal/poll",nil);poll.Header.Set("X-Admin-Token",settings.AdminPathSecret)
	connected:=httptest.NewRecorder();handler.ServeHTTP(connected,poll)
	if connected.Code!=http.StatusOK||!strings.Contains(connected.Body.String(),"connected"){t.Fatalf("connected status=%d body=%s",connected.Code,connected.Body.String())}
	if _,err:=os.Stat(settings.DataDir+"/tidal-token.json");err!=nil{t.Fatalf("token was not persisted: %v",err)}
}

func TestTidalAdminStatusAndLogoutRequireAdminToken(t *testing.T) {
	settings:=config.Defaults();settings.AdminPathSecret="admin-secret-123456";settings.DataDir=t.TempDir()
	tidal:=provider.NewTidal(settings,nil)
	if err:=tidal.SaveDeviceToken(provider.TidalDeviceToken{AccessToken:"access",RefreshToken:"refresh",ExpiresIn:3600});err!=nil{t.Fatal(err)}
	h:=&Handler{settings:settings,tidal:tidal,dash:map[string]dashEntry{}}
	mux:=http.NewServeMux()
	mux.HandleFunc("/admin/tidal/status",h.tidalStatus)
	mux.HandleFunc("/admin/tidal/logout",h.tidalLogout)
	handler:=h.secure(mux)
	unauthorized:=httptest.NewRecorder()
	handler.ServeHTTP(unauthorized,httptest.NewRequest(http.MethodGet,"/admin/tidal/status",nil))
	if unauthorized.Code!=http.StatusUnauthorized{t.Fatalf("status without token = %d",unauthorized.Code)}
	statusReq:=httptest.NewRequest(http.MethodGet,"/admin/tidal/status",nil);statusReq.Header.Set("X-Admin-Token",settings.AdminPathSecret)
	statusRec:=httptest.NewRecorder();handler.ServeHTTP(statusRec,statusReq)
	if statusRec.Code!=http.StatusOK||!strings.Contains(statusRec.Body.String(),"\"configured\":true"){t.Fatalf("status response=%d %s",statusRec.Code,statusRec.Body.String())}
	logoutReq:=httptest.NewRequest(http.MethodPost,"/admin/tidal/logout",nil);logoutReq.Header.Set("X-Admin-Token",settings.AdminPathSecret)
	logoutRec:=httptest.NewRecorder();handler.ServeHTTP(logoutRec,logoutReq)
	if logoutRec.Code!=http.StatusOK||!strings.Contains(logoutRec.Body.String(),"disconnected"){t.Fatalf("logout response=%d %s",logoutRec.Code,logoutRec.Body.String())}
	if tidal.Status().Configured{t.Fatal("logout did not clear provider state")}
}

func TestTidalAdminHealthEndpointChecksProvider(t *testing.T) {
	upstream:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		_ = json.NewEncoder(w).Encode(map[string]any{"countryCode":"CH","userId":"tidal-user"})
	}))
	defer upstream.Close()
	settings:=config.Defaults();settings.AdminPathSecret="admin-secret-123456";settings.TidalAPIBaseURL=upstream.URL;settings.TidalAccessToken="valid-access"
	h:=&Handler{settings:settings,tidal:provider.NewTidal(settings,upstream.Client()),dash:map[string]dashEntry{}}
	mux:=http.NewServeMux();mux.HandleFunc("/admin/tidal/health",h.tidalHealth)
	handler:=h.secure(mux)
	req:=httptest.NewRequest(http.MethodPost,"/admin/tidal/health",nil);req.Header.Set("X-Admin-Token",settings.AdminPathSecret)
	rec:=httptest.NewRecorder();handler.ServeHTTP(rec,req)
	if rec.Code!=http.StatusOK{t.Fatalf("health status=%d body=%s",rec.Code,rec.Body.String())}
	if !strings.Contains(rec.Body.String(),"\"healthy\":true"){t.Fatalf("health response=%s",rec.Body.String())}
}


func TestQobuzAdminHealthAndStatusRequireAdminToken(t *testing.T) {
	upstream:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		if r.URL.Path!="/user/login" { http.NotFound(w,r); return }
		_ = json.NewEncoder(w).Encode(map[string]any{"user_auth_token":"valid-token","user":map[string]any{"id":"qobuz-user"}})
	}))
	defer upstream.Close()
	settings:=config.Defaults()
	settings.AdminPathSecret="admin-secret-123456"
	settings.QobuzBaseURL=upstream.URL
	settings.QobuzAppSecret="app-secret"
	settings.QobuzUserAuthToken="valid-token"
	settings.QobuzUserID="qobuz-user"
	h:=NewHandler(settings,stats.New(""))
	h.qobuz=provider.NewQobuz(settings,upstream.Client())
	unauthorized:=httptest.NewRecorder()
	h.ServeHTTP(unauthorized,httptest.NewRequest(http.MethodGet,"/admin/qobuz/status",nil))
	if unauthorized.Code!=http.StatusUnauthorized { t.Fatalf("status without token = %d",unauthorized.Code) }
	req:=httptest.NewRequest(http.MethodPost,"/admin/qobuz/health",nil)
	req.Header.Set("X-Admin-Token",settings.AdminPathSecret)
	rec:=httptest.NewRecorder()
	h.ServeHTTP(rec,req)
	if rec.Code!=http.StatusOK||!strings.Contains(rec.Body.String(),"\"healthy\":true") {
		t.Fatalf("Qobuz health response=%d %s",rec.Code,rec.Body.String())
	}
	req=httptest.NewRequest(http.MethodGet,"/admin/qobuz/status",nil)
	req.Header.Set("X-Admin-Token",settings.AdminPathSecret)
	rec=httptest.NewRecorder()
	h.ServeHTTP(rec,req)
	if rec.Code!=http.StatusOK||!strings.Contains(rec.Body.String(),"\"user_id\":\"qobuz-user\"") {
		t.Fatalf("Qobuz status response=%d %s",rec.Code,rec.Body.String())
	}
}

func TestQobuzAdminLogoutRequiresTokenAndClearsSavedCredentials(t *testing.T) {
	settings := config.Defaults()
	settings.AdminPathSecret = "admin-secret-123456"
	settings.DataDir = t.TempDir()
	settings.QobuzUserAuthToken = "saved-token"
	settings.QobuzUserID = "qobuz-user"
	q := provider.NewQobuz(settings, nil)
	if err := os.WriteFile(settings.TokenPath(), []byte(`{"user_auth_token":"saved-token","user_id":"qobuz-user"}`), 0600); err != nil { t.Fatal(err) }
	h := NewHandler(settings, stats.New(""))
	h.qobuz = q
	unauthorized := httptest.NewRecorder()
	h.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodPost, "/admin/qobuz/logout", nil))
	if unauthorized.Code != http.StatusUnauthorized { t.Fatalf("logout without token = %d", unauthorized.Code) }
	req := httptest.NewRequest(http.MethodPost, "/admin/qobuz/logout", nil)
	req.Header.Set("X-Admin-Token", settings.AdminPathSecret)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "disconnected") { t.Fatalf("logout response=%d %s", rec.Code, rec.Body.String()) }
	if q.Status().Configured { t.Fatal("Qobuz remained configured after logout") }
	if _, err := os.Stat(settings.TokenPath()); !os.IsNotExist(err) { t.Fatalf("saved token still exists: %v", err) }
}
