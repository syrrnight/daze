package quality

import "testing"

func TestNormalizeAndPlans(t *testing.T) {
	cases:=map[string]string{"":"max","HI-RES":"max","dolby_atmos":"max","cd":"lossless","mp3-320":"high","data-saver":"low","unknown":"max"}
	for input,want:=range cases{if got:=Normalize(input);got!=want{t.Errorf("Normalize(%q)=%q want %q",input,got,want)}}
	if got:=FormatPlan("lossless");len(got)!=2||got[0]!=6||got[1]!=5{t.Fatalf("plan=%v",got)}
}
func TestStreamReportsDeliveredQuality(t *testing.T) {
	depth:=16;rate:=44.1
	got:=Stream(27,&depth,&rate,"audio/flac",false)
	if got.Quality!="Lossless · 16-bit / 44.1 kHz"{t.Fatalf("%+v",got)}
	depth=24;rate=96
	got=Stream(7,&depth,&rate,"audio/flac",false)
	if got.Quality!="Hi-Res · 24-bit / 96 kHz"{t.Fatalf("%+v",got)}
}
func TestAtmosAndMP3(t *testing.T) {
	got:=Stream(27,nil,nil,"audio/eac3",false)
	if !got.IsAtmos||got.Codec!="eac3"||got.SampleRate==nil||*got.SampleRate!=48000{t.Fatalf("%+v",got)}
	got=Stream(5,nil,nil,"audio/mpeg",false)
	if got.Format!="mp3"||got.Bitrate==nil||*got.Bitrate!=320000{t.Fatalf("%+v",got)}
}
func TestSearchLabels(t *testing.T) {
	if f,q:=SearchLabels(true,"high",false);f!="mp3"||q!="MP3_320"{t.Fatalf("%s %s",f,q)}
	if f,q:=SearchLabels(true,"max",false);f!="flac"||q!="HI_RES_LOSSLESS"{t.Fatalf("%s %s",f,q)}
}
