package emailvalidator

import (
	"strings"
)

// Common consumer and personal free email provider domains.
var personalEmailDomains = map[string]struct{}{
	// Google
	"gmail.com":      {},
	"googlemail.com": {},

	// Yahoo
	"yahoo.com":      {},
	"ymail.com":      {},
	"rocketmail.com": {},
	"yahoo.co.uk":    {},
	"yahoo.ca":       {},
	"yahoo.fr":       {},
	"yahoo.de":       {},
	"yahoo.es":       {},
	"yahoo.it":       {},
	"yahoo.com.br":   {},
	"yahoo.com.au":   {},
	"yahoo.co.in":    {},
	"yahoo.co.jp":    {},

	// Microsoft
	"hotmail.com":   {},
	"hotmail.co.uk": {},
	"hotmail.fr":    {},
	"hotmail.de":    {},
	"hotmail.es":    {},
	"hotmail.it":    {},
	"outlook.com":   {},
	"outlook.co.uk": {},
	"outlook.fr":    {},
	"outlook.de":    {},
	"live.com":      {},
	"live.co.uk":    {},
	"live.fr":       {},
	"msn.com":       {},
	"passport.com":  {},

	// Apple
	"icloud.com": {},
	"me.com":     {},
	"mac.com":    {},

	// AOL
	"aol.com": {},
	"aim.com": {},

	// Proton
	"proton.me":      {},
	"protonmail.com": {},
	"pm.me":          {},

	// Zoho personal
	"zoho.com": {},

	// Mail.com & GMX
	"mail.com":   {},
	"email.com":  {},
	"usa.com":    {},
	"post.com":   {},
	"dr.com":     {},
	"europe.com": {},
	"asia.com":   {},
	"gmx.com":    {},
	"gmx.net":    {},
	"gmx.de":     {},
	"gmx.at":     {},

	// Other regional / secure / popular personal providers
	"yandex.com":     {},
	"yandex.ru":      {},
	"ya.ru":          {},
	"mail.ru":        {},
	"inbox.ru":       {},
	"list.ru":        {},
	"bk.ru":          {},
	"tutanota.com":   {},
	"tuta.com":       {},
	"tuta.io":        {},
	"fastmail.com":   {},
	"fastmail.fm":    {},
	"hey.com":        {},
	"web.de":         {},
	"freenet.de":     {},
	"libero.it":      {},
	"virgilio.it":    {},
	"orange.fr":      {},
	"wanadoo.fr":     {},
	"free.fr":        {},
	"sfr.fr":         {},
	"laposte.net":    {},
	"bol.com.br":     {},
	"uol.com.br":     {},
	"terra.com.br":   {},
	"rediffmail.com": {},
	"daum.net":       {},
	"naver.com":      {},

	// Common disposable email domains
	"10minutemail.com":  {},
	"tempmail.com":      {},
	"guerrillamail.com": {},
	"mailinator.com":    {},
	"throwawaymail.com": {},
	"temp-mail.org":     {},
	"dispostable.com":   {},
	"trashmail.com":     {},
}

// IsPersonalEmail returns true if the given email address belongs to a known
// personal, consumer, or disposable email service provider.
func IsPersonalEmail(email string) bool {
	parts := strings.Split(strings.TrimSpace(strings.ToLower(email)), "@")
	if len(parts) != 2 {
		return false
	}
	domain := strings.TrimSpace(parts[1])
	if domain == "" {
		return false
	}

	_, exists := personalEmailDomains[domain]
	return exists
}
