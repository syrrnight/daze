package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/syrrnight/daze/hires-addon/config"
)

func TestTidalHealthChecksSessionAndSubscription(t *testing.T) {
	server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		if r.Header.Get("Authorization")!="Bearer access"{t.Errorf("authorization = %q",r.Header.Get("Authorization"))}
		switch r.URL.Path {
		case "/sessions":
			_ = json.NewEncoder(w).Encode(map[string]any{"countryCode":"CH","userId":"user-42"})
		case "/users/user-42/subscription":
			if r.URL.Query().Get("countryCode")!="CH"{t.Errorf("countryCode = %q",r.URL.Query().Get("countryCode"))}
			_ = json.NewEncoder(w).Encode(map[string]any{"subscription":map[string]any{"type":"HIFI_PLUS"}})
		default:http.NotFound(w,r)
		}
	}))
	defer server.Close()
	settings:=config.Defaults();settings.TidalAPIBaseURL=server.URL;settings.TidalAccessToken="access";settings.TidalCountryCode="US"
	tidal:=NewTidal(settings,server.Client())
	status:=tidal.CheckHealth(context.Background())
	if !status.Configured||!status.Healthy||status.TokenOK==nil||!*status.TokenOK{t.Fatalf("unexpected status: %#v",status)}
	if status.UserID!="user-42"||status.CountryCode!="CH"||status.Subscription!="Tidal HIFI_PLUS"{t.Fatalf("account metadata missing: %#v",status)}
	if status.TokenCheckedAt==nil||status.HealthLatencyMS<=0{t.Fatalf("health timing missing: %#v",status)}
}

func TestTidalHealthMarksInvalidSessionUnhealthy(t *testing.T) {
	server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){w.WriteHeader(http.StatusUnauthorized);_,_=w.Write([]byte("{}"))}))
	defer server.Close()
	settings:=config.Defaults();settings.TidalAPIBaseURL=server.URL;settings.TidalAccessToken="bad"
	status:=NewTidal(settings,server.Client()).CheckHealth(context.Background())
	if status.Healthy||status.TokenOK==nil||*status.TokenOK||status.TokenError==""{t.Fatalf("invalid session reported healthy: %#v",status)}
}

func TestTidalLogoutClearsMemoryAndPersistedCredentials(t *testing.T) {
	dir:=t.TempDir();settings:=config.Defaults();settings.DataDir=dir
	tidal:=NewTidal(settings,nil)
	if err:=tidal.SaveDeviceToken(TidalDeviceToken{AccessToken:"access",RefreshToken:"refresh",ExpiresIn:3600,UserID:"user"});err!=nil{t.Fatal(err)}
	if err:=tidal.Logout();err!=nil{t.Fatal(err)}
	if tidal.Status().Configured{t.Fatal("logout left account configured")}
	if _,err:=os.Stat(filepath.Join(dir,"tidal-token.json"));!os.IsNotExist(err){t.Fatalf("token file still exists: %v",err)}
}

func TestTidalHealthMonitorChecksImmediatelyAndStopsOnCancellation(t *testing.T) {
	server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		_ = json.NewEncoder(w).Encode(map[string]any{"countryCode":"CH","userId":"monitor-user"})
	}))
	defer server.Close()
	settings:=config.Defaults();settings.TidalAPIBaseURL=server.URL;settings.TidalAccessToken="access"
	tidal:=NewTidal(settings,server.Client())
	ctx,cancel:=context.WithCancel(context.Background())
	result:=make(chan TidalStatus,1)
	go tidal.RunHealthMonitor(ctx,time.Hour,func(status TidalStatus){result<-status;cancel()})
	select {
	case status:=<-result:
		if !status.Healthy {t.Fatalf("initial monitored health check failed: %#v",status)}
	case <-time.After(2*time.Second):
		cancel()
		t.Fatal("health monitor did not perform its startup check")
	}
}


func TestTidalRecordsSuccessfulTokenRecovery(t *testing.T) {
	server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
		if r.URL.Path!="/token" {http.NotFound(w,r);return}
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token":"recovered-access","refresh_token":"rotated-refresh","expires_in":3600})
	}))
	defer server.Close()
	settings:=config.Defaults();settings.DataDir=t.TempDir();settings.TidalAuthBaseURL=server.URL;settings.TidalClientID="client";settings.TidalClientSecret="secret";settings.TidalAccessToken="expired";settings.TidalRefreshToken="refresh";settings.TidalTokenExpiresAt=1
	tidal:=NewTidal(settings,server.Client())
	if err:=tidal.ensureToken(context.Background());err!=nil{t.Fatal(err)}
	status:=tidal.Status()
	if status.RecoveryAttempts!=1||status.LastRecoveryAttempt==nil||status.LastRecoverySuccess==nil||status.RecoveryError!=""{t.Fatalf("recovery status not recorded: %#v",status)}
	if status.LastRecoverySuccess.Before(*status.LastRecoveryAttempt){t.Fatalf("recovery success predates attempt: %#v",status)}
}

func TestTidalRecordsFailedTokenRecovery(t *testing.T) {
	server:=httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){w.WriteHeader(http.StatusUnauthorized)}))
	defer server.Close()
	settings:=config.Defaults();settings.TidalAuthBaseURL=server.URL;settings.TidalClientID="client";settings.TidalClientSecret="secret";settings.TidalAccessToken="expired";settings.TidalRefreshToken="refresh";settings.TidalTokenExpiresAt=1
	tidal:=NewTidal(settings,server.Client())
	if err:=tidal.ensureToken(context.Background());err==nil{t.Fatal("expected refresh failure")}
	status:=tidal.Status()
	if status.RecoveryAttempts!=1||status.LastRecoveryAttempt==nil||status.LastRecoverySuccess!=nil||status.RecoveryError==""{t.Fatalf("failed recovery status not recorded: %#v",status)}
}
