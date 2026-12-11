package stats
import ("path/filepath";"testing";"time")
func TestAddonAndMonitorCounters(t *testing.T){s:=New("");s.Begin("search",true);s.End(200,20*time.Millisecond,true,"search");s.Begin("admin",false);s.End(200,10*time.Millisecond,false,"admin");v:=s.Snapshot();if v["total_requests_all_time"]!=int64(1)||v["monitor_requests"]!=int64(1){t.Fatalf("%#v",v)}}
func TestQualityAndPersistence(t *testing.T){if QualityTier("FLAC Hi-Res",24,96000,false,"flac")!="hires_24bit"{t.Fatal("quality classification")};p:=filepath.Join(t.TempDir(),"data","stats.json");s:=New(p);s.RecordClient("user","stream");s.RecordStreamServed("qobuz","FLAC",false,24,96000,false,"flac");if e:=s.Save(true);e!=nil{t.Fatal(e)};r:=New(p);if r.TotalStreams!=1{t.Fatalf("persisted streams=%d",r.TotalStreams)}}
func TestHourlyHealthBucket(t *testing.T){s:=New("");s.Begin("stream",true);s.End(503,time.Millisecond,true,"stream");v:=s.HourlyTimeline(1);if len(v)!=1||v[0]["status"]!="down"{t.Fatalf("%#v",v)}}
