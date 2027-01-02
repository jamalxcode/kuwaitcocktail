package browser

import (
	"slices"
	"testing"
)

func TestStreamsOfAPage(t *testing.T) {
	a, b := "https://v.example/amplify_video/2138687736903032832/pl/", "https://v.example/amplify_video/2138296919491219456/pl/"
	got := streamsIn([]string{a + "ooGnu2Yy4jt3ahlB.m3u8", b + "DpayLgX1vUvL8vgc.m3u8", a + "avc1/480x270/M55hu3cSeDxV4WXt.m3u8", b + "mp4a/32000/EGuFRmfG5zKLj9J3.m3u8", "https://other.example/live.m3u8"})
	if !slices.Equal(got, []string{a + "ooGnu2Yy4jt3ahlB.m3u8", b + "DpayLgX1vUvL8vgc.m3u8", "https://other.example/live.m3u8"}) {
		t.Error(got)
	}
}
