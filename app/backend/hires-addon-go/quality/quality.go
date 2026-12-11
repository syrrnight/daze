package quality

import ("strings"; "math")

type Option struct { Value, Label string }
var Options = []Option{
	{"max","Hi-Res & Dolby Atmos (24-bit / 192 kHz FLAC)"},
	{"lossless","CD Lossless (16-bit / 44.1 kHz FLAC)"},
	{"high","High Fidelity (320 kbps AAC / MP3)"},
	{"low","Data Saver (96–128 kbps)"},
}
var plans = map[string][]int{"max":{27,7,6,5},"lossless":{6,5},"high":{5},"low":{5}}

func Normalize(value string) string {
	v:=strings.ToLower(strings.TrimSpace(value))
	switch v {
	case "","max","best","auto","maximum","hires","hi-res","hi_res","high-res","highres","hi res","atmos","spatial","dolby","dolby_atmos","dolby-atmos": return "max"
	case "lossless","flac","cd","cd-quality","quality": return "lossless"
	case "high","320","mp3","mp3-320","mp3_320","aac": return "high"
	case "low","128","96","min","minimum","saver","data-saver": return "low"
	default:return "max"
	}
}
func FormatPlan(value string) []int { p:=plans[Normalize(value)];return append([]int(nil),p...) }

type StreamMeta struct {
	Format, Codec, Container, Quality string
	SampleRate, BitDepth, Bitrate *int
	IsAtmos bool
}
func Stream(formatID int, bitDepth *int, sampleRateKHz *float64, mimeType string, atmos bool) StreamMeta {
	mime:=strings.ToLower(mimeType)
	rate:=rateHz(sampleRateKHz)
	depth:=bitDepth
	if depth==nil { var d int;switch formatID {case 5,6:d=16;case 7,27:d=24};if d!=0{depth=&d} }
	isMP3:=formatID==5||strings.Contains(mime,"mpeg")||strings.Contains(mime,"mp3")
	if atmos||containsAny(mime,"atmos","eac3","ec-3","ac-4","ac4") {
		codec:="eac3";if containsAny(mime,"ac-4","ac4"){codec="ac4"}
		if rate==nil {v:=48000;rate=&v};if depth==nil{v:=16;depth=&v}
		bitrate:=768000;if codec=="ac4"{bitrate=448000}
		return StreamMeta{Format:codec,Codec:codec,Container:"m4a",Quality:"Dolby Atmos",SampleRate:rate,BitDepth:depth,Bitrate:&bitrate,IsAtmos:true}
	}
	if isMP3 { if rate==nil{v:=44100;rate=&v};d:=16;b:=320000;return StreamMeta{Format:"mp3",Codec:"mp3",Container:"mp3",Quality:label("MP3",&d,rate,"MP3 320 kbps"),SampleRate:rate,BitDepth:&d,Bitrate:&b} }
	hires:=(depth!=nil&&*depth>=24)||(rate!=nil&&*rate>48000)
	prefix:="Lossless";if hires{prefix="Hi-Res"}
	return StreamMeta{Format:"flac",Codec:"flac",Container:"flac",Quality:label(prefix,depth,rate,prefix),SampleRate:rate,BitDepth:depth}
}
func SearchLabels(hiresStreamable bool, requested string, atmos bool)(string,string) {
	q:=Normalize(requested)
	if q=="high"||q=="low"{return "mp3","MP3_320"}
	raw:=strings.ToLower(strings.TrimSpace(requested))
	if atmos||raw=="atmos"||raw=="spatial"||raw=="dolby"||raw=="dolby_atmos"||raw=="dolby-atmos"{return "eac3","DOLBY_ATMOS"}
	if q=="lossless"{return "flac","LOSSLESS"}
	if hiresStreamable{return "flac","HI_RES_LOSSLESS"}
	return "flac","LOSSLESS"
}
func rateHz(khz *float64)*int { if khz==nil||*khz<=0{return nil};v:=int(math.Round(*khz));if *khz<1000{v=int(math.Round(*khz*1000))};return &v }
func label(prefix string,depth,rate *int,fallback string)string {if depth!=nil&&rate!=nil{return prefix+" · "+itoa(*depth)+"-bit / "+formatKHz(*rate)+" kHz"};return fallback}
func containsAny(s string,parts ...string)bool{for _,p:=range parts{if strings.Contains(s,p){return true}};return false}
func itoa(v int)string {if v==0{return "0"};neg:="";if v<0{neg="-";v=-v};b:=[20]byte{};i:=len(b);for v>0{i--;b[i]=byte('0'+v%10);v/=10};return neg+string(b[i:])}
func formatKHz(rate int)string {whole:=rate/1000;rem:=rate%1000;if rem==0{return itoa(whole)};if rem%100==0{return itoa(whole)+"."+itoa(rem/100)};if rem%10==0{s:=itoa(rem/10);if len(s)==1{s="0"+s};return itoa(whole)+"."+s};s:=itoa(rem);for len(s)<3{s="0"+s};for strings.HasSuffix(s,"0"){s=s[:len(s)-1]};return itoa(whole)+"."+s}
