package agent

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/jamalxcode/kuwaitcocktail/internal/privacy"
)

// On banks, payment services and email the AI asks before every action, whatever
// the approval setting says: a mistake there is costly and hard to undo.
var strictSites, mailSites = map[string]bool{}, map[string]bool{}

func init() {
	for _, s := range strings.Fields(`
		nbk.com kfh.com burgan.com e-gulfbank.com gulfbank.com.kw bankboubyan.com cbk.com eahli.com abk.com.kw warbabank.com kib.com.kw ibank.com.kw knet.com.kw cbk.gov.kw
		alrajhibank.com.sa alahli.com riyadbank.com emiratesnbd.com bankfab.com adcb.com mashreq.com qnb.com dohabank.qa bankmuscat.com nbbonline.com
		paypal.com wise.com revolut.com stripe.com venmo.com cash.app zellepay.com westernunion.com skrill.com payoneer.com tap.company myfatoorah.com
		chase.com bankofamerica.com wellsfargo.com citi.com citibank.com capitalone.com americanexpress.com usbank.com hsbc.com barclays.co.uk lloydsbank.com natwest.com santander.com monzo.com starlingbank.com n26.com ing.com
		schwab.com fidelity.com vanguard.com interactivebrokers.com robinhood.com etrade.com etoro.com coinbase.com binance.com kraken.com blockchain.com
		proton.me protonmail.com fastmail.com zoho.com gmx.com gmx.net mail.com mail.ru tutanota.com tuta.com hey.com hotmail.com`) {
		strictSites[s] = true
	}
	for _, s := range strings.Fields(`proton.me protonmail.com fastmail.com zoho.com gmx.com gmx.net mail.com mail.ru tutanota.com tuta.com hey.com hotmail.com`) {
		mailSites[s] = true
	}
}

var (
	strictHost = regexp.MustCompile(`(^|[.-])(web|e|my)?(mail|email|bank|banking|ebanking|netbank)\d*[.-]|bank\.[a-z.]+$|^outlook\.|(^|\.)bank$`)
	bankHost   = regexp.MustCompile(`(^|[.-])(web|e|my)?(bank|banking|ebanking|netbank)\d*[.-]|bank\.[a-z.]+$|(^|\.)bank$`)
	strictPath = regexp.MustCompile(`^/(mail|webmail|owa|email)(/|$)`)
)

// Bank reports whether an address is a bank's or a payment service's.
func Bank(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	s := privacy.Site(raw)
	return strictSites[s] && !mailSites[s] || bankHost.MatchString(strings.ToLower(u.Hostname()))
}

func strict(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return false
	}
	h := strings.ToLower(u.Hostname())
	return strictSites[privacy.Site(raw)] || strictHost.MatchString(h) || strictPath.MatchString(u.Path)
}
