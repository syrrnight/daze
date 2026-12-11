package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultsAndDerivedValues(t *testing.T) {
	s:=Defaults()
	if s.AddonID!="app.aveu.night.hires"||s.SearchLimit!=25||s.QobuzTimeoutSeconds!=25 {t.Fatalf("unexpected defaults: %+v",s)}
	s.AddonPathSecret="0123456789abcdef"
	if s.RoutePrefix()!="/s/0123456789abcdef"{t.Fatal(s.RoutePrefix())}
	s.QobuzAppSecret="app-secret";s.QobuzEmail="user@example.com";s.QobuzPassword="secret"
	if !s.CanPasswordLogin()||!s.QobuzConfigured(){t.Fatal("expected password login configuration")}
	if s.QobuzPasswordValue()!="5ebe2294ecd0e0f08eab7690d2a6ee69"{t.Fatal(s.QobuzPasswordValue())}
}
func TestLoadEnvironmentValidation(t *testing.T) {
	t.Setenv("SEARCH_LIMIT","51")
	if _,err:=Load();err==nil{t.Fatal("expected range error")}
	t.Setenv("SEARCH_LIMIT","25");t.Setenv("ADDON_PATH_SECRET","short")
	if _,err:=Load();err==nil{t.Fatal("expected secret validation error")}
}
func TestLoadDotEnvAndEnvironmentOverride(t *testing.T) {
	dir:=t.TempDir();old,_:=os.Getwd();if err:=os.Chdir(dir);err!=nil{t.Fatal(err)};defer os.Chdir(old)
	if err:=os.WriteFile(filepath.Join(dir,".env"),[]byte("ADDON_NAME='from-file'\nSEARCH_LIMIT=20\n"),0600);err!=nil{t.Fatal(err)}
	t.Setenv("ADDON_NAME","from-env")
	s,err:=Load();if err!=nil{t.Fatal(err)}
	if s.AddonName!="from-env"||s.SearchLimit!=20{t.Fatalf("unexpected settings: %+v",s)}
}
