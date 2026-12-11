package plays

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestRecordPageAndTierFiltering(t *testing.T) {
	l:=New("")
	l.Record("a","Track One","Artist","Album","","hires_24bit","client-1")
	l.Record("a","Track One","Artist","Album","","hires_24bit","client-1")
	l.Record("b","Other","Artist Two","Album","","lossless_16bit","client-2")
	rows,total:=l.Page("track",10,"hires_24bit",0)
	if total!=1 || len(rows)!=1 || rows[0].Plays!=2 || rows[0].Listeners!=1 {t.Fatalf("unexpected page: %#v total=%d",rows,total)}
	if got:=l.Totals();got.Plays!=3 || got.Tracks!=2 {t.Fatalf("unexpected totals: %#v",got)}
}
func TestPersistenceDropsListenerHashesButKeepsCounts(t *testing.T) {
	path:=filepath.Join(t.TempDir(),"data","plays.json")
	l:=New(path);l.Record("id","Title","Artist","Album","art","dolby_atmos","client")
	if err:=l.Save(true);err!=nil {t.Fatal(err)}
	info,err:=os.Stat(path);if err!=nil {t.Fatal(err)};if info.Mode().Perm()!=0600 {t.Fatalf("expected private file, got %o",info.Mode().Perm())}
	b,_:=os.ReadFile(path);var raw map[string]any;if err=json.Unmarshal(b,&raw);err!=nil {t.Fatal(err)}
	reloaded:=New(path);rows:=reloaded.Top(1);if len(rows)!=1 || rows[0].Listeners!=1 {t.Fatalf("listener aggregate lost: %#v",rows)}
	reloaded.Record("id","Title","Artist","Album","art","dolby_atmos","client")
	if got:=reloaded.Top(1)[0].Listeners;got!=2 {t.Fatalf("new process should count listener again, got %d",got)}
}
func TestRecentAndTimeline(t *testing.T) {
	l:=New("");l.Record("id","Title","Artist","","","high_320","x")
	if got:=l.Recent(1);len(got)!=1 || got[0].Tier!="high_320" {t.Fatalf("unexpected recent: %#v",got)}
	if got:=l.Timeline(24);len(got)!=24 {t.Fatalf("expected 24 hourly buckets, got %d",len(got))}
}
