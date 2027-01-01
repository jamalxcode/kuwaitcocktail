package browser

import (
	"encoding/json"
	"regexp"
)

// Advertising and tracking hosts blocked when loaded by another site.
var trackers = []string{
	"2mdn.net", "3lift.com", "adform.net", "adjust.com", "adnxs.com", "adroll.com", "adsafeprotected.com", "adsrvr.org",
	"adsymptotic.com", "advertising.com", "agkn.com", "amazon-adsystem.com", "amplitude.com", "app-measurement.com",
	"appsflyer.com", "app.link", "bat.bing.com", "bidswitch.net", "bluekai.com", "bounceexchange.com", "branch.io", "braze.com",
	"casalemedia.com", "chartbeat.com", "chartbeat.net", "clarity.ms", "clicktale.net", "connect.facebook.net", "contextweb.com",
	"crazyegg.com", "criteo.com", "criteo.net", "crwdcntrl.net", "ct.pinterest.com", "demdex.net", "doubleclick.net",
	"doubleverify.com", "everesttech.net", "exelator.com", "eyeota.net", "flashtalking.com", "fullstory.com",
	"google-analytics.com", "googleadservices.com", "googlesyndication.com", "googletagmanager.com", "googletagservices.com",
	"heapanalytics.com", "hotjar.com", "hotjar.io", "hs-analytics.net", "id5-sync.com", "indexww.com", "inspectlet.com",
	"ipredictive.com", "krxd.net", "kissmetrics.com", "liadm.com", "lijit.com", "logrocket.io", "lr-ingest.io",
	"luckyorange.com", "mathtag.com", "media.net", "mixpanel.com", "moatads.com", "mookie1.com", "mouseflow.com", "mxpnl.com",
	"newrelic.com", "nr-data.net", "omtrdc.net", "onesignal.com", "openx.net", "optimizely.com", "outbrain.com",
	"parsely.com", "permutive.com", "pubmatic.com", "px.ads.linkedin.com", "quantcount.com", "quantserve.com", "rlcdn.com",
	"rubiconproject.com", "sc-static.net", "scorecardresearch.com", "segment.com", "segment.io", "semasio.net",
	"sharethis.com", "sharethrough.com", "simpli.fi", "sitescout.com", "smartadserver.com", "snap.licdn.com",
	"static.ads-twitter.com", "analytics.twitter.com", "ads-twitter.com", "analytics.tiktok.com", "taboola.com", "tapad.com",
	"teads.tv", "tealiumiq.com", "tr.snapchat.com", "tremorhub.com", "turn.com", "undertone.com", "yieldmo.com", "zemanta.com",
	"adcolony.com", "applovin.com", "chartboost.com", "inmobi.com", "mc.yandex.ru", "an.yandex.ru", "hubapi.com",
}

// blockRules is a WebKit content rule list: no trackers, no third-party cookies.
func blockRules() string {
	type m = map[string]any
	rules := []m{{
		"trigger": m{"url-filter": ".*", "load-type": []string{"third-party"}},
		"action":  m{"type": "block-cookies"},
	}}
	for _, h := range trackers {
		rules = append(rules, m{
			"trigger": m{"url-filter": `^https?://([^/:]+\.)?` + regexp.QuoteMeta(h) + `[/:?]`, "load-type": []string{"third-party"}},
			"action":  m{"type": "block"},
		})
	}
	b, _ := json.Marshal(rules)
	return string(b)
}
