package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// feedPage is a page of posts like those of the large sites: players fed in parts under a
// cover that takes every click, a menu of its own, pictures that say nothing about the
// stream, and a stream of another video asked for first.
const feedPage = `<!doctype html><title>Home</title><style>.box{position:relative;width:480px;height:270px}video,.cover{position:absolute;inset:0;width:100%;height:100%}</style>
<article><p>Some Radio</p><p>@someradio</p><time datetime="2026-12-30T10:00:00Z">30 Dec</time><p>Another post with a film</p><div class="box" id="a"><video muted src="/v.mp4"></video><div class="cover"></div></div></article>
<article><p>Harbour News</p><p>@harbour</p><time datetime="2026-12-31T10:00:00Z">31 Dec</time><p>The harbour opens again / see it</p><div class="box" id="b"><video muted id="v" poster="/custom.png"></video><div class="cover"></div></div></article>
<p id="words">Only words</p><iframe id="f" src="OTHER/feed-in" width="500" height="290"></iframe>
<script>addEventListener('contextmenu',e=>{e.preventDefault();document.title='the site’s own menu'});
(async()=>{await fetch('/short.m3u8');await fetch('/told/f.m3u8');
const ms=new MediaSource();v.src=URL.createObjectURL(ms);ms.onsourceopen=async()=>{
const all=await Promise.all(['v.mp4','a.mp4'].map(f=>fetch('/'+f).then(r=>r.arrayBuffer())));
const bufs=[ms.addSourceBuffer('video/mp4; codecs="avc1.64000c"'),ms.addSourceBuffer('audio/mp4; codecs="mp4a.40.2"')];
await Promise.all(bufs.map((b,i)=>new Promise(r=>{b.onupdateend=r;b.appendBuffer(all[i])})));ms.endOfStream()}})()</script>`

// mixedPage has a player that gets the second half in a lower quality.
const mixedPage = `<!doctype html><title>Mixed</title><video id="v" muted width="640" height="360"></video><script>
const ms=new MediaSource();v.src=URL.createObjectURL(ms);ms.onsourceopen=async()=>{
const [hi,lo]=await Promise.all(['/v.mp4','/low.mp4'].map(f=>fetch(f).then(r=>r.arrayBuffer()).then(b=>new Uint8Array(b))));
const cut=(u,a,z)=>{const d=new DataView(u.buffer),head=[],parts=[];for(let i=0;i<u.length;){const n=d.getUint32(i),k=String.fromCharCode(...u.slice(i+4,i+8)),b=u.slice(i,i+n);if(k==='moof')parts.push([b]);else if(k==='mdat')parts.at(-1)?.push(b);else if(/ftyp|moov/.test(k))head.push(b);i+=n}
const m=parts.length/2|0;return new Blob([...head,...parts.slice(a?m:0,z?parts.length:m).flat()]).arrayBuffer()};
const b=ms.addSourceBuffer('video/mp4; codecs="avc1.64000c"');for(const x of [await cut(hi,0,0),await cut(lo,1,1)])await new Promise(r=>{b.onupdateend=r;b.appendBuffer(x)});
ms.endOfStream()}</script>`

// clutterPage has an advert, a frame of another site, a window over everything, a list whose
// parts have made-up names, and a picture with words.
const clutterPage = `<!doctype html><title>Clutter</title><style>.promo-box{width:300px;height:90px;background:#fc8}.a1b2c3d{height:30px}#win{position:fixed;inset:0;background:#0008;z-index:9}body{overflow:hidden}</style>
<main><h1 id="h">The harbour</h1><p id="p">Opens again</p></main>
<section><div class="promo-box"><p id="buy">Buy shoes now</p></div></section>
<iframe id="slot-48213" src="OTHER/feed-in" width="300" height="100"></iframe>
<ul><li class="a1b2c3d">One</li><li class="a1b2c3d">Two</li><li class="a1b2c3d">Three</li><li class="a1b2c3d">Four</li><li class="a1b2c3d">Five</li><li class="a1b2c3d">Six</li></ul>
<div style="position:relative;width:260px;height:80px"><img id="pic" src="/words.svg" width="260" height="80"><div id="cover" style="position:absolute;inset:0"></div></div>
<div id="win"><div style="margin:60px;background:#fff">Join our list <b id="join">Yes</b></div></div>`

// feed serves what feedPage needs, and says whether the address was one of those.
func feed(w http.ResponseWriter, r *http.Request, other string) bool {
	dir := "internal/media/testdata/"
	switch p := r.URL.Path; {
	case p == "/feed":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, strings.Replace(feedPage, "OTHER", other, 1))
	case p == "/feed-in":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><title>Framed</title><body style="margin:0"><video muted src="/v.mp4" width="480" height="270"></video>`)
	case p == "/mixed":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, mixedPage)
	case p == "/clutter":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, strings.Replace(clutterPage, "OTHER", other, 1))
	case p == "/words.svg":
		w.Header().Set("Content-Type", "image/svg+xml")
		fmt.Fprint(w, `<svg xmlns="http://www.w3.org/2000/svg" width="1040" height="320"><rect width="1040" height="320" fill="#fff"/><text x="40" y="120" font-family="Helvetica" font-size="64">The harbour opens at nine</text><text x="40" y="230" font-family="Helvetica" font-size="40">Bring your own boat</text></svg>`)
	case p == "/shelf":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, `<!doctype html><title>Shelf</title><a href="/watch?v=1"><img src="/x.png" style="display:block;width:320px;height:180px;background:#888"></a>`)
	case p == "/watch":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, strings.Replace(playerPage, "<title>Player", "<title>(3) A day at sea - SomeTube", 1))
	case p == "/short.m3u8":
		fmt.Fprint(w, "#EXTM3U\n#EXT-X-TARGETDURATION:2\n#EXTINF:2,\nts0.ts\n#EXT-X-ENDLIST\n")
	case p == "/told/fi.mp4": // a header that tells the length, as some sites send
		b, _ := os.ReadFile(dir + "fi.mp4")
		for kind, at := range map[string][2]int{"mvhd": {16, 12}, "tkhd": {20, 0}, "mdhd": {16, 12}} {
			for i := 0; ; i++ {
				n := bytes.Index(b[i:], []byte(kind))
				if n < 0 {
					break
				}
				i += n
				scale := uint32(1000)
				if at[1] > 0 {
					scale = binary.BigEndian.Uint32(b[i+4+at[1]:])
				}
				binary.BigEndian.PutUint32(b[i+4+at[0]:], 6*scale)
			}
		}
		w.Write(b)
	case strings.HasPrefix(p, "/told/"):
		http.ServeFile(w, r, dir+filepath.Base(p))
	default:
		return false
	}
	return true
}

// menuOf right-clicks the middle of an element and chooses pick.
func menuOf(host any, tab int, sel, pick string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	h := host.(interface {
		RunScript(context.Context, int, string) (string, error)
		Menu(context.Context, int, float64, float64, string) (string, error)
	})
	var x, y float64
	s, _ := h.RunScript(ctx, tab, fmt.Sprintf("const e=document.querySelector(%q);e.scrollIntoView({block:'center'});await new Promise(r=>setTimeout(r,250));const r=e.getBoundingClientRect();return (r.x+Math.min(r.width/2,200))+' '+(r.y+r.height/2)", sel))
	fmt.Sscan(strings.Trim(s, `"`), &x, &y)
	m, err := h.Menu(ctx, tab, x, y, pick)
	if err != nil {
		return err.Error()
	}
	return m
}
