package stats

import (
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "os"
 "path/filepath"
 "strings"
 "strconv"
 "sync"
 "time"
)

const maxClients = 50000

type bucket struct { Requests int; OK int; ClientErr int; Err int }
type TrafficStats struct {
 mu sync.Mutex
 path string
 started time.Time
 Requests int64
 MonitorRequests int64
 TotalRequests int64
 TotalSearches int64
 TotalStreams int64
 QobuzStreams int64
 TidalStreams int64
 FailoverResolutions int64
 FailoverStreams int64
 LastFailover int64
 PrecacheResolutions int64
 AverageResponseMS float64
 MonitorAverageResponseMS float64
 InFlight int
 PeakInFlight int
 SearchHits int64
 SearchMisses int64
 StreamHits int64
 StreamMisses int64
 ClientRateLimited int64
 byEndpoint map[string]int64
 statuses map[int]int64
 endpointStatus map[string]map[int]int64
 clients map[string]bool
 clientsTruncated bool
 allTimeUsers map[string]bool
 allTimeUserCount int64
 userLastSeen map[string]int64
 streamerLastSeen map[string]int64
 qualityTiers map[string]int64
 failoverReasons map[string]int64
 hourly map[int64]bucket
 daily map[int64]bucket
 incidents []Incident
 observedQuality map[string]ObservedQuality
 dirty bool
 lastSave time.Time
}

func New(path string) *TrafficStats {
 s:=&TrafficStats{path:path,started:time.Now(),byEndpoint:map[string]int64{},statuses:map[int]int64{},endpointStatus:map[string]map[int]int64{},clients:map[string]bool{},allTimeUsers:map[string]bool{},userLastSeen:map[string]int64{},streamerLastSeen:map[string]int64{},qualityTiers:map[string]int64{},failoverReasons:map[string]int64{},hourly:map[int64]bucket{},daily:map[int64]bucket{},observedQuality:map[string]ObservedQuality{}}
 if path!="" {s.load()}
 return s
}
func subjectHash(v string) string { h:=sha256.Sum256([]byte("aveu-client:"+v));return hex.EncodeToString(h[:])[:16] }
func QualityTier(label string,depth,rate int,atmos bool,codec string) string {
 l,c:=strings.ToLower(label),strings.ToLower(codec)
 if atmos||c=="eac3"||c=="ec-3"||c=="ec3"||c=="ac-4"||c=="ac4"||strings.Contains(l,"atmos"){return "dolby_atmos"}
 if strings.Contains(l,"mp3")||strings.Contains(l,"aac")||c=="mp3"||c=="aac"{return "high_320"}
 if depth>=24||rate>48000||strings.Contains(l,"hi-res"){return "hires_24bit"}
 if depth>=16||strings.Contains(l,"lossless")||strings.Contains(l,"flac")||c=="flac"{return "lossless_16bit"}
 return "high_320"
}
func (s *TrafficStats) load() {
 b,e:=os.ReadFile(s.path);if e!=nil{return}
 var d map[string]any;if json.Unmarshal(b,&d)!=nil{return}
 s.TotalRequests=number(d["total_requests_all_time"]);s.TotalSearches=number(d["total_searches_all_time"]);s.TotalStreams=number(d["total_streams_all_time"])
 s.QobuzStreams=number(d["qobuz_streams_served"]);s.TidalStreams=number(d["tidal_streams_served"]);s.FailoverResolutions=number(d["failover_resolutions"]);s.FailoverStreams=number(d["failover_streams_served"]);s.LastFailover=number(d["last_failover_at"]);s.PrecacheResolutions=number(d["precache_resolutions"]);s.allTimeUserCount=number(d["all_time_user_count"]);if raw,ok:=d["all_time_users"].([]any);ok{for _,v:=range raw{if h,ok:=v.(string);ok{s.allTimeUsers[h]=true}}};if s.allTimeUserCount<int64(len(s.allTimeUsers)){s.allTimeUserCount=int64(len(s.allTimeUsers))}; if raw,ok:=d["daily"].(map[string]any);ok { for k,v:=range raw { if n,e:=strconv.ParseInt(k,10,64);e==nil { if m,ok:=v.(map[string]any);ok { s.daily[n]=bucket{Requests:int(number(m["req"])),OK:int(number(m["ok"])),ClientErr:int(number(m["client_err"])),Err:int(number(m["err"]))} } } } }; if raw,ok:=d["incidents"].([]any);ok { for _,v:=range raw { if m,ok:=v.(map[string]any);ok { s.incidents=append(s.incidents,Incident{At:number(m["at"]),StartedAt:number(m["started_at"]),EndedAt:number(m["ended_at"]),Count:max64(1,number(m["count"])),Kind:stringValue(m["kind"]),Severity:stringValue(m["severity"]),Provider:stringValue(m["provider"]),Detail:sanitizeIncident(stringValue(m["detail"]))}) } } }; if raw,ok:=d["observed_quality"].(map[string]any);ok { for k,v:=range raw { if m,ok:=v.(map[string]any);ok { s.observedQuality[k]=ObservedQuality{BitDepth:int(number(m["bit_depth"])),SampleRate:int(number(m["sample_rate"])),QualityLabel:stringValue(m["quality_label"])} } } }
}
func number(v any) int64 {switch n:=v.(type){case float64:return int64(n);case int64:return n};return 0}
func (s *TrafficStats) Begin(endpoint string,addon bool) {
 s.mu.Lock();defer s.mu.Unlock();s.Requests++;s.byEndpoint[endpoint]++;if addon{s.TotalRequests++;if endpoint=="search"{s.TotalSearches++}}else{s.MonitorRequests++};s.InFlight++;if s.InFlight>s.PeakInFlight{s.PeakInFlight=s.InFlight};s.dirty=true
}
func (s *TrafficStats) RecordClient(subject,endpoint string) {
 if subject==""{return};s.mu.Lock();defer s.mu.Unlock()
 if !s.clients[subject]{if len(s.clients)<maxClients{s.clients[subject]=true}else{s.clientsTruncated=true}}
 h:=subjectHash(subject);now:=time.Now().Unix();s.userLastSeen[h]=now;if endpoint=="stream"||endpoint=="dash"{s.streamerLastSeen[h]=now}
 if !s.allTimeUsers[h]{s.allTimeUserCount++;if len(s.allTimeUsers)<maxClients{s.allTimeUsers[h]=true}else{for k:=range s.allTimeUsers{delete(s.allTimeUsers,k);break}}};s.dirty=true
}
func (s *TrafficStats) End(status int,elapsed time.Duration,addon bool,endpoint string) {
 s.mu.Lock();defer s.mu.Unlock();s.statuses[status]++;if s.InFlight>0{s.InFlight--}
 if addon {if s.endpointStatus[endpoint]==nil{s.endpointStatus[endpoint]=map[int]int64{}};s.endpointStatus[endpoint][status]++
 ms:=float64(elapsed)/float64(time.Millisecond);if ms<0{ms=0};if ms>2500{ms=2500};if s.AverageResponseMS==0{s.AverageResponseMS=ms}else{s.AverageResponseMS=.9*s.AverageResponseMS+.1*ms}
 now:=time.Now();h,d:=now.Unix()/3600,now.Unix()/86400;hb,db:=s.hourly[h],s.daily[d];hb.Requests++;db.Requests++
 if status>=200&&status<400||status==401{hb.OK++;db.OK++}else if status<500&&status>=400{hb.ClientErr++;db.ClientErr++}else{hb.Err++;db.Err++};s.hourly[h],s.daily[d]=hb,db;if status>=500 { s.recordIncidentLocked("upstream_error","HTTP "+strconv.Itoa(status)+" on addon route",now.Unix()) };s.dirty=true
 } else if elapsed>=0 {ms:=float64(elapsed)/float64(time.Millisecond);if s.MonitorAverageResponseMS==0{s.MonitorAverageResponseMS=ms}else{s.MonitorAverageResponseMS=.85*s.MonitorAverageResponseMS+.15*ms}}
}
func (s *TrafficStats) RecordStreamServed(provider,label string,failover bool,depth,rate int,atmos bool,codec string) {
 s.mu.Lock();defer s.mu.Unlock();if provider=="qobuz"{s.QobuzStreams++};if provider=="tidal"{s.TidalStreams++};s.TotalStreams=s.QobuzStreams+s.TidalStreams
 if failover{s.FailoverStreams++;s.LastFailover=time.Now().Unix()};s.qualityTiers[QualityTier(label,depth,rate,atmos,codec)]++;s.observeQualityLocked(provider,label,depth,rate);s.dirty=true
}
func (s *TrafficStats) RecordFailover(reason string) {s.mu.Lock();defer s.mu.Unlock();s.FailoverResolutions++;if reason==""{reason="provider failover"};s.failoverReasons[reason]++;s.LastFailover=time.Now().Unix();s.recordIncidentLocked("failover",reason,s.LastFailover);s.dirty=true}
func (s *TrafficStats) RecordPrecacheResolution(){s.mu.Lock();s.PrecacheResolutions++;s.dirty=true;s.mu.Unlock()}
func (s *TrafficStats) SearchCache(hit bool){s.mu.Lock();if hit{s.SearchHits++}else{s.SearchMisses++};s.mu.Unlock()}
func (s *TrafficStats) StreamCache(hit bool){s.mu.Lock();if hit{s.StreamHits++}else{s.StreamMisses++};s.mu.Unlock()}
func (s *TrafficStats) ActiveUserCounts() map[string]int64 {
 s.mu.Lock();defer s.mu.Unlock();now:=time.Now().Unix();var a,b,c,d int64
 for _,ts:=range s.userLastSeen{age:=now-ts;if age<=90{a++};if age<=3600{b++};if age<=86400{c++}}
 for _,ts:=range s.streamerLastSeen{if now-ts<=300{d++}}
 return map[string]int64{"active_now":a,"active_now_window_seconds":90,"active_streamers_5m":d,"active_streamers_window_seconds":300,"active_1h":b,"active_24h":c,"total_all_time":s.allTimeUserCount}
}
func (s *TrafficStats) HourlyTimeline(hours int) []map[string]any {
 if hours<1{hours=1};s.mu.Lock();defer s.mu.Unlock();cur:=time.Now().Unix()/3600;out:=make([]map[string]any,0,hours)
 for i:=hours-1;i>=0;i--{h:=cur-int64(i);b:=s.hourly[h];status:="up";if b.Requests==0{status="idle"}else if float64(b.Err)/float64(b.Requests)>.5{status="down"}else if b.Err>0||b.Requests>=5&&float64(b.ClientErr)/float64(b.Requests)>=.5{status="degraded"}
 out=append(out,map[string]any{"hour_epoch":h*3600,"requests":b.Requests,"total":b.Requests,"ok":b.OK,"client_err":b.ClientErr,"errors":b.Err,"status":status})};return out
}
func (s *TrafficStats) Snapshot() map[string]any {
 s.mu.Lock();defer s.mu.Unlock();hits:=s.SearchHits+s.StreamHits;ops:=hits+s.SearchMisses+s.StreamMisses;rate:=float64(0);if ops>0{rate=float64(hits)/float64(ops)*100}
 return map[string]any{"uptime_seconds":int64(time.Since(s.started).Seconds()),"requests":s.Requests,"total_requests_all_time":s.TotalRequests,"total_searches_all_time":s.TotalSearches,"total_streams_all_time":s.TotalStreams,"streams_served":s.TotalStreams,"monitor_requests":s.MonitorRequests,"monitor_avg_response_ms":s.MonitorAverageResponseMS,"by_endpoint":s.byEndpoint,"clients":len(s.clients),"clients_truncated":s.clientsTruncated,"users":s.activeUserCountsLocked(time.Now().Unix()),"in_flight":s.InFlight,"peak_in_flight":s.PeakInFlight,"avg_response_ms":s.AverageResponseMS,"providers":map[string]any{"qobuz_streams":s.QobuzStreams,"tidal_streams":s.TidalStreams,"streams_served":s.TotalStreams,"failovers":s.FailoverResolutions,"failover_resolutions":s.FailoverResolutions,"failover_streams_served":s.FailoverStreams,"failover_reasons":s.failoverReasons,"last_failover_at":s.LastFailover},"quality_tiers":s.qualityTiers,"observed_quality":s.observedQuality,"endpoint_status":s.endpointStatus,"statuses":s.statuses,"daily":s.dailyTimelineLocked(30),"incidents":s.recentIncidentsLocked(12),"precache_resolutions":s.PrecacheResolutions,"cache":map[string]any{"hit_rate_percent":rate,"search":map[string]int64{"hits":s.SearchHits,"misses":s.SearchMisses},"stream":map[string]int64{"hits":s.StreamHits,"misses":s.StreamMisses}},"client_rate_limited":s.ClientRateLimited}
}
func (s *TrafficStats) Save(force bool) error {
 if s.path==""{return nil};s.mu.Lock();if !force&&(!s.dirty||time.Since(s.lastSave)<15*time.Second){s.mu.Unlock();return nil}
 d:=map[string]any{"total_requests_all_time":s.TotalRequests,"total_searches_all_time":s.TotalSearches,"total_streams_all_time":s.TotalStreams,"qobuz_streams_served":s.QobuzStreams,"tidal_streams_served":s.TidalStreams,"failover_resolutions":s.FailoverResolutions,"failover_streams_served":s.FailoverStreams,"last_failover_at":s.LastFailover,"precache_resolutions":s.PrecacheResolutions,"daily":bucketMap(s.daily),"incidents":s.incidents,"observed_quality":s.observedQuality,"all_time_user_count":s.allTimeUserCount,"all_time_users":keys(s.allTimeUsers),"updated_at":time.Now().Unix()}
 s.dirty=false;s.lastSave=time.Now();s.mu.Unlock()
 b,e:=json.Marshal(d);if e!=nil{return e};if e=os.MkdirAll(filepath.Dir(s.path),0755);e!=nil{return e};tmp:=s.path+".tmp";if e=os.WriteFile(tmp,b,0600);e!=nil{return e};return os.Rename(tmp,s.path)
}
func keys(m map[string]bool) []string {out:=make([]string,0,len(m));for k:=range m{out=append(out,k)};return out}
