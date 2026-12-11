// Package plays implements the bounded, aggregate public play ledger.
package plays

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

var TierOrder = []string{"dolby_atmos", "hires_24bit", "lossless_16bit", "high_320"}
var TierLabels = map[string]string{"dolby_atmos":"Dolby Atmos", "hires_24bit":"24-bit Hi-Res", "lossless_16bit":"CD lossless", "high_320":"High 320 kbps"}

const maxTracks = 2000
const maxRecent = 200
const maxListenersPerTrack = 200
const maxHours = 48

type Track struct {
	ID string `json:"id"`
	Title string `json:"title"`
	Artist string `json:"artist"`
	Album string `json:"album"`
	Artwork string `json:"artwork"`
	Plays int `json:"plays"`
	Quality map[string]int `json:"quality"`
	Listeners int `json:"listeners"`
	FirstSeen int64 `json:"first_seen"`
	LastSeen int64 `json:"last_seen"`
	listenerHashes map[string]struct{}
}

type Recent struct {
	ID string `json:"id"`
	Title string `json:"title"`
	Artist string `json:"artist"`
	Artwork string `json:"artwork"`
	Tier string `json:"tier"`
	At int64 `json:"at"`
}

type Hour struct { Hour int64 `json:"hour"`; Tiers map[string]int `json:"tiers"` }
type diskState struct { Total int64 `json:"total"`; Tracks []*Track `json:"tracks"`; Recent []Recent `json:"recent"`; Hourly []Hour `json:"hourly"` }

type Ledger struct {
	mu sync.RWMutex
	writeMu sync.Mutex
	path string
	salt string
	tracks map[string]*Track
	recent []Recent
	hourly map[int64]map[string]int
	total int64
	dirty bool
	lastSave time.Time
}

func New(path string) *Ledger {
	var saltBytes [32]byte
	_, _ = rand.Read(saltBytes[:])
	l := &Ledger{path:path, salt:hex.EncodeToString(saltBytes[:]), tracks:map[string]*Track{}, hourly:map[int64]map[string]int{}}
	if path != "" { l.load() }
	return l
}

func hourEpoch(ts int64) int64 { return ts - ts%3600 }
func (l *Ledger) clientHash(client string) string {
	sum := sha256.Sum256([]byte(l.salt + client))
	return hex.EncodeToString(sum[:])[:12]
}

func (l *Ledger) load() {
	b, err := os.ReadFile(l.path); if err != nil { return }
	var raw diskState
	if json.Unmarshal(b, &raw) != nil { return }
	l.total = raw.Total
	for _, t := range raw.Tracks { if t != nil && t.ID != "" { t.listenerHashes=map[string]struct{}{}; if t.Quality==nil {t.Quality=map[string]int{}}; l.tracks[t.ID]=t } }
	if len(raw.Recent)>maxRecent { raw.Recent=raw.Recent[:maxRecent] }; l.recent=raw.Recent
	for _, h := range raw.Hourly { l.hourly[h.Hour]=h.Tiers }
	l.trimHours(time.Now().Unix())
}

func (l *Ledger) Record(trackID,title,artist,album,artwork,tier,client string) {
	if trackID=="" { return }
	if !validTier(tier) { tier="high_320" }
	now:=time.Now().Unix(); clientKey:=""; if client!="" {clientKey=l.clientHash(client)}
	l.mu.Lock(); defer l.mu.Unlock()
	l.total++
	t:=l.tracks[trackID]
	if t==nil { t=&Track{ID:trackID,Title:nonempty(title,"Unknown track"),Artist:artist,Album:album,Artwork:artwork,FirstSeen:now,Quality:map[string]int{},listenerHashes:map[string]struct{}{}}; l.tracks[trackID]=t; l.evict(trackID) } else {
		if (t.Title=="" || t.Title=="Unknown track") && title!="" {t.Title=title}; if t.Artist=="" {t.Artist=artist}; if t.Album=="" {t.Album=album}; if t.Artwork=="" {t.Artwork=artwork}
	}
	t.Plays++; t.Quality[tier]++; t.LastSeen=now
	if clientKey!="" && len(t.listenerHashes)<maxListenersPerTrack { if _,ok:=t.listenerHashes[clientKey]; !ok {t.listenerHashes[clientKey]=struct{}{}; t.Listeners++} }
	hour:=hourEpoch(now); if l.hourly[hour]==nil {l.hourly[hour]=map[string]int{}}; l.hourly[hour][tier]++; l.trimHours(now)
	l.recent=append([]Recent{{ID:t.ID,Title:t.Title,Artist:t.Artist,Artwork:t.Artwork,Tier:tier,At:now-now%60}},l.recent...)
	if len(l.recent)>maxRecent {l.recent=l.recent[:maxRecent]}
	l.dirty=true
}
func nonempty(v,fallback string) string {if v=="" {return fallback}; return v}
func validTier(t string) bool {for _,v:=range TierOrder {if t==v{return true}};return false}
func (l *Ledger) evict(keep string) {
	for len(l.tracks)>maxTracks { victim:=""; for id,t:=range l.tracks {if id==keep {continue}; if victim=="" || t.Plays<l.tracks[victim].Plays || (t.Plays==l.tracks[victim].Plays && t.LastSeen<l.tracks[victim].LastSeen) {victim=id}}; if victim=="" {return}; delete(l.tracks,victim) }
}
func (l *Ledger) trimHours(now int64) {cut:=hourEpoch(now)-maxHours*3600; for h:=range l.hourly {if h<cut {delete(l.hourly,h)}}}

func (l *Ledger) Save(force bool) error {
	if l.path=="" {return nil}
	l.writeMu.Lock(); defer l.writeMu.Unlock()
	l.mu.Lock()
	if !l.dirty && !force {l.mu.Unlock();return nil}
	if !force && !l.lastSave.IsZero() && time.Since(l.lastSave)<20*time.Second {l.mu.Unlock();return nil}
	state:=diskState{Total:l.total,Recent:append([]Recent(nil),l.recent...)}
	for _,t:=range l.tracks {copyT:=*t;copyT.listenerHashes=nil;state.Tracks=append(state.Tracks,&copyT)}
	for h,tiers:=range l.hourly {copyTiers:=map[string]int{};for k,v:=range tiers {copyTiers[k]=v};state.Hourly=append(state.Hourly,Hour{Hour:h,Tiers:copyTiers})}
	l.dirty=false; l.mu.Unlock()
	data,err:=json.Marshal(state); if err!=nil {l.mu.Lock();l.dirty=true;l.mu.Unlock();return err}
	if err=os.MkdirAll(filepath.Dir(l.path),0755);err!=nil {l.mu.Lock();l.dirty=true;l.mu.Unlock();return err}
	tmp:=l.path+".tmp"; f,err:=os.OpenFile(tmp,os.O_CREATE|os.O_TRUNC|os.O_WRONLY,0600); if err==nil {_,err=f.Write(data); if e:=f.Close();err==nil {err=e}}
	if err==nil {err=os.Rename(tmp,l.path)}
	if err!=nil { _=os.Remove(tmp);l.mu.Lock();l.dirty=true;l.mu.Unlock();return err }
	l.mu.Lock();l.lastSave=time.Now();l.mu.Unlock();return nil
}

type QualityCount struct {Key string `json:"key"`; Label string `json:"label"`; Count int `json:"count"`; Share float64 `json:"share,omitempty"`}
type Row struct {ID string `json:"id"`;Title string `json:"title"`;Artist string `json:"artist"`;Album string `json:"album"`;Artwork string `json:"artwork"`;Plays int `json:"plays"`;Listeners int `json:"listeners"`;LastSeen int64 `json:"lastSeen"`;Quality []QualityCount `json:"quality"`}
func row(t *Track) Row {
	total:=0;for _,v:=range t.Quality {total+=v};if total==0 {total=1}
	r:=Row{ID:t.ID,Title:t.Title,Artist:t.Artist,Album:t.Album,Artwork:t.Artwork,Plays:t.Plays,Listeners:t.Listeners,LastSeen:t.LastSeen}
	for _,k:=range TierOrder {if n:=t.Quality[k];n>0 {r.Quality=append(r.Quality,QualityCount{Key:k,Label:TierLabels[k],Count:n,Share:float64(n)/float64(total)})}}
	return r
}
func matches(t *Track,tokens []string,tier string) bool {
	if tier!="" && t.Quality[tier]==0 {return false}
	h:=strings.ToLower(t.Title+" "+t.Artist+" "+t.Album);for _,v:=range tokens {if !strings.Contains(h,v) {return false}};return true
}
func (l *Ledger) Page(query string,limit int,tier string,offset int) ([]Row,int) {
	tier=strings.ToLower(strings.TrimSpace(tier));if tier=="all" {tier=""};if tier!="" && !validTier(tier) {return []Row{},0}
	q:=strings.ToLower(strings.TrimSpace(query));if len(q)>200 {q=q[:200]};tokens:=strings.Fields(q);if offset<0 {offset=0};if limit<0 {limit=0}
	l.mu.RLock();defer l.mu.RUnlock();found:=make([]*Track,0)
	for _,t:=range l.tracks {if matches(t,tokens,tier) {found=append(found,t)}}
	sort.Slice(found,func(i,j int)bool {a,b:=found[i],found[j];if a.Plays!=b.Plays{return a.Plays>b.Plays};if a.Listeners!=b.Listeners{return a.Listeners>b.Listeners};if a.FirstSeen!=b.FirstSeen{return a.FirstSeen<b.FirstSeen};return a.ID<b.ID})
	total:=len(found);if offset>=total || limit==0 {return []Row{},total};end:=offset+limit;if end>total {end=total};out:=make([]Row,0,end-offset);for _,t:=range found[offset:end] {out=append(out,row(t))};return out,total
}
func (l *Ledger) Top(limit int) []Row {r,_:=l.Page("",limit,"",0);return r}
func (l *Ledger) Search(query string,limit int,tier string,offset int) []Row {r,_:=l.Page(query,limit,tier,offset);return r}
func (l *Ledger) Recent(limit int) []Recent {
	if limit<0 {limit=0};l.mu.RLock();defer l.mu.RUnlock();rows:=append([]Recent(nil),l.recent...);sort.SliceStable(rows,func(i,j int)bool{return rows[i].At>rows[j].At});if limit<len(rows) {rows=rows[:limit]};return rows
}
func (l *Ledger) FilterRecent(query string,limit int,tier string) []Recent {
	tier=strings.ToLower(strings.TrimSpace(tier));if tier=="all" {tier=""};if tier!=""&&!validTier(tier) {return []Recent{}}
	q:=strings.ToLower(strings.TrimSpace(query));if len(q)>200 {q=q[:200]};tokens:=strings.Fields(q);if limit<0 {limit=0};if limit==0{return []Recent{}}
	l.mu.RLock();defer l.mu.RUnlock();rows:=append([]Recent(nil),l.recent...);sort.SliceStable(rows,func(i,j int)bool{return rows[i].At>rows[j].At});out:=[]Recent{}
	for _,v:=range rows {if tier!=""&&v.Tier!=tier {continue};t:=l.tracks[v.ID];hay:=strings.ToLower(v.Title+" "+v.Artist);if t!=nil {hay+=" "+strings.ToLower(t.Album)};ok:=true;for _,token:=range tokens {if !strings.Contains(hay,token) {ok=false;break}};if ok {out=append(out,v);if len(out)>=limit {break}}};return out
}
type Totals struct {Plays int64 `json:"plays"`;Tracks int `json:"tracks"`;Listeners int `json:"listeners"`;Tiers []QualityCount `json:"tiers"`}
func (l *Ledger) Totals() Totals {
	l.mu.RLock();defer l.mu.RUnlock();counts:=map[string]int{};listeners:=0
	for _,t:=range l.tracks {for k,v:=range t.Quality {counts[k]+=v};listeners+=t.Listeners}
	out:=Totals{Plays:l.total,Tracks:len(l.tracks),Listeners:listeners};for _,k:=range TierOrder {out.Tiers=append(out.Tiers,QualityCount{Key:k,Label:TierLabels[k],Count:counts[k]})};return out
}
type TimelineRow struct {Hour int64 `json:"hour"`;Total int `json:"total"`;Tiers map[string]int `json:"tiers"`}
func (l *Ledger) Timeline(hours int) []TimelineRow {
	if hours<1 {hours=1};now:=hourEpoch(time.Now().Unix());l.mu.RLock();defer l.mu.RUnlock();out:=make([]TimelineRow,0,hours)
	for i:=hours-1;i>=0;i-- {h:=now-int64(i)*3600;tiers:=map[string]int{};total:=0;for _,k:=range TierOrder {if n:=l.hourly[h][k];n>0 {tiers[k]=n;total+=n}};out=append(out,TimelineRow{Hour:h,Total:total,Tiers:tiers})};return out
}
